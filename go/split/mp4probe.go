package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"sort"
	"strings"
)

type mp4STTSRun struct {
	count uint32
	delta uint32
}

type mp4CTTSRun struct {
	count  uint32
	offset int64
}

type mp4STSCRun struct {
	firstChunk      uint32
	samplesPerChunk uint32
}

type mp4TrackData struct {
	handler    string
	codec      string
	timescale  uint32
	duration   uint64
	width      int
	height     int
	hasEdit    bool
	editCount  uint32
	editMediaT int64
	editRate   int16
	stts       []mp4STTSRun
	ctts       []mp4CTTSRun
	hasSTSS    bool
	stss       []uint32
	stsc       []mp4STSCRun
	stszFixed  uint32
	stszCount  uint32
	stszSizes  []uint32
	chunkOffs  []uint64
}

func isMP4ProbeExt(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".mp4", ".m4v", ".mov":
		return true
	default:
		return false
	}
}

// tryProbeMP4 parses ISO BMFF (MP4/MOV/M4V) moov metadata and sync-sample tables in pure Go
// without launching ffprobe subprocesses. Returns (nil, false) for non-MP4, fragmented MP4,
// complex edit lists, or unrecognized codecs so the caller falls back cleanly to ffprobe.
func tryProbeMP4(absPath string, fileSize int64, videoOnly bool) (*MediaInfo, bool) {
	if !isMP4ProbeExt(absPath) || fileSize < 16 {
		return nil, false
	}

	f, err := openSharedReadFile(absPath)
	if err != nil {
		return nil, false
	}
	defer f.Close()

	var (
		hasFtyp       bool
		moovBuf       []byte
		minMdatOffset int64 = -1
		totalMdatData int64
		hdr           [16]byte
	)

	offset := int64(0)
	for boxIdx := 0; offset+8 <= fileSize && boxIdx < 512; boxIdx++ {
		if _, err := f.ReadAt(hdr[:8], offset); err != nil {
			break
		}
		boxSize := int64(binary.BigEndian.Uint32(hdr[:4]))
		boxType := string(hdr[4:8])
		hdrSize := int64(8)
		if boxSize == 1 {
			if offset+16 > fileSize {
				return nil, false
			}
			if _, err := f.ReadAt(hdr[8:16], offset+8); err != nil {
				return nil, false
			}
			sz64 := binary.BigEndian.Uint64(hdr[8:16])
			if sz64 < 16 || sz64 > uint64(fileSize-offset) {
				return nil, false
			}
			boxSize = int64(sz64)
			hdrSize = 16
		} else if boxSize == 0 {
			boxSize = fileSize - offset
		} else if boxSize < 8 || offset+boxSize > fileSize {
			return nil, false
		}

		payloadOff := offset + hdrSize
		payloadSize := boxSize - hdrSize
		switch boxType {
		case "ftyp":
			hasFtyp = true
		case "mdat":
			if minMdatOffset < 0 || payloadOff < minMdatOffset {
				minMdatOffset = payloadOff
			}
			totalMdatData += payloadSize
		case "moov":
			const maxMoovBytes = 64 * 1024 * 1024
			if payloadSize <= 0 || payloadSize > maxMoovBytes {
				return nil, false
			}
			buf := make([]byte, payloadSize)
			if _, err := io.ReadFull(io.NewSectionReader(f, payloadOff, payloadSize), buf); err != nil {
				return nil, false
			}
			moovBuf = buf
		case "moof":
			// Fragmented MP4 requires scanning all fragments -> fall back to ffprobe
			return nil, false
		}

		offset += boxSize
	}

	if !hasFtyp || len(moovBuf) < 8 {
		return nil, false
	}

	var (
		mvhdTimescale uint32
		mvhdDuration  uint64
		tracks        []mp4TrackData
		hasMvex       bool
	)

	if !walkMP4Boxes(moovBuf, func(bType string, payload []byte) bool {
		switch bType {
		case "mvex":
			hasMvex = true
			return false
		case "mvhd":
			ts, dur, ok := parseMP4TimescaleDuration(payload)
			if ok {
				mvhdTimescale = ts
				mvhdDuration = dur
			}
		case "trak":
			var tr mp4TrackData
			if !parseMP4Track(payload, videoOnly, &tr) {
				return false
			}
			tracks = append(tracks, tr)
		}
		return true
	}) || hasMvex || len(tracks) == 0 {
		return nil, false
	}

	var videoTr *mp4TrackData
	var audioTr *mp4TrackData
	for i := range tracks {
		switch tracks[i].handler {
		case "vide":
			if videoTr == nil {
				videoTr = &tracks[i]
			}
		case "soun":
			if audioTr == nil {
				audioTr = &tracks[i]
			}
		}
	}
	if videoTr == nil || videoTr.codec == "" || videoTr.width <= 0 || videoTr.height <= 0 || videoTr.timescale == 0 {
		return nil, false
	}
	if !videoTr.hasSTSS || len(videoTr.stss) == 0 || len(videoTr.stts) == 0 {
		return nil, false
	}
	if videoTr.hasEdit && (videoTr.editCount > 1 || videoTr.editMediaT < 0 || videoTr.editRate != 1) {
		return nil, false
	}
	if audioTr != nil && audioTr.codec == "" {
		return nil, false
	}

	var totalSamples uint64
	var totalTicks uint64
	for _, r := range videoTr.stts {
		totalSamples += uint64(r.count)
		totalTicks += uint64(r.count) * uint64(r.delta)
	}
	if totalSamples == 0 || totalTicks == 0 {
		return nil, false
	}

	// Guard against overflowing memory with corrupt tables
	if !videoOnly {
		if len(videoTr.chunkOffs) == 0 || len(videoTr.stsc) == 0 {
			return nil, false
		}
		if videoTr.stszFixed == 0 && uint64(len(videoTr.stszSizes)) < totalSamples {
			return nil, false
		}
	}

	var durSec float64
	if videoTr.duration > 0 {
		durSec = float64(videoTr.duration) / float64(videoTr.timescale)
	}
	sttsDurSec := float64(totalTicks) / float64(videoTr.timescale)
	if durSec <= 0 {
		durSec = sttsDurSec
	}
	if durSec <= 0 && mvhdTimescale > 0 && mvhdDuration > 0 {
		durSec = float64(mvhdDuration) / float64(mvhdTimescale)
	}
	if durSec <= 0 {
		return nil, false
	}

	fps := 0.0
	if sttsDurSec > 0 {
		fps = float64(totalSamples) / sttsDurSec
	}

	syncSorted := append([]uint32(nil), videoTr.stss...)
	sort.Slice(syncSorted, func(i, j int) bool { return syncSorted[i] < syncSorted[j] })

	var minChunkOffset uint64 = math.MaxUint64
	if minMdatOffset >= 0 {
		minChunkOffset = uint64(minMdatOffset)
	} else {
		for i := range tracks {
			if len(tracks[i].chunkOffs) > 0 && tracks[i].chunkOffs[0] < minChunkOffset {
				minChunkOffset = tracks[i].chunkOffs[0]
			}
		}
	}

	var cumBytesResolver *mp4OffsetResolver
	if !videoOnly {
		cumBytesResolver = newMP4OffsetResolver(videoTr)
	}

	// Walk STTS/CTTS linearly to resolve exact PTS of every sync sample
	records := make([]KeyframeRecord, 0, len(syncSorted))
	tsScale := float64(videoTr.timescale)
	editOffsetTicks := int64(0)
	if videoTr.hasEdit && videoTr.editMediaT > 0 {
		editOffsetTicks = videoTr.editMediaT
	}

	sttsIdx := 0
	sttsRem := videoTr.stts[0].count
	sttsDelta := int64(videoTr.stts[0].delta)

	cttsIdx := 0
	var cttsRem uint32
	var cttsOff int64
	if len(videoTr.ctts) > 0 {
		cttsRem = videoTr.ctts[0].count
		cttsOff = videoTr.ctts[0].offset
	}

	syncCursor := 0
	var dts int64
	minPTS := int64(math.MaxInt64)
	baseSampleLimit := uint64(64)
	if totalSamples < baseSampleLimit {
		baseSampleLimit = totalSamples
	}
	// First determine earliest PTS across initial samples (matches ffmpeg container start_time normalization)
	{
		si := 0
		sr := videoTr.stts[0].count
		sd := int64(videoTr.stts[0].delta)
		ci := 0
		var cr uint32
		var co int64
		if len(videoTr.ctts) > 0 {
			cr = videoTr.ctts[0].count
			co = videoTr.ctts[0].offset
		}
		var d int64
		for s := uint64(0); s < baseSampleLimit; s++ {
			pts := d + co
			if pts < minPTS {
				minPTS = pts
			}
			d += sd
			sr--
			for sr == 0 && si+1 < len(videoTr.stts) {
				si++
				sr = videoTr.stts[si].count
				sd = int64(videoTr.stts[si].delta)
			}
			if len(videoTr.ctts) > 0 {
				cr--
				for cr == 0 && ci+1 < len(videoTr.ctts) {
					ci++
					cr = videoTr.ctts[ci].count
					co = videoTr.ctts[ci].offset
				}
			}
		}
		if minPTS == int64(math.MaxInt64) {
			minPTS = 0
		}
	}

	baseTicks := minPTS
	if editOffsetTicks > baseTicks {
		baseTicks = editOffsetTicks
	}

	for sampleIdx := uint64(1); sampleIdx <= totalSamples && syncCursor < len(syncSorted); sampleIdx++ {
		pts := dts + cttsOff
		for syncCursor < len(syncSorted) && uint64(syncSorted[syncCursor]) <= sampleIdx {
			if uint64(syncSorted[syncCursor]) == sampleIdx {
				relSec := float64(pts-baseTicks) / tsScale
				if relSec < 0 {
					relSec = 0
				}
				var cb int64
				if cumBytesResolver != nil {
					if off, ok := cumBytesResolver.offsetForSample(sampleIdx); ok && off >= minChunkOffset {
						cb = int64(off - minChunkOffset)
					}
				}
				records = append(records, KeyframeRecord{
					RelSec:   relSec,
					CumBytes: cb,
				})
			}
			syncCursor++
		}

		dts += sttsDelta
		sttsRem--
		for sttsRem == 0 && sttsIdx+1 < len(videoTr.stts) {
			sttsIdx++
			sttsRem = videoTr.stts[sttsIdx].count
			sttsDelta = int64(videoTr.stts[sttsIdx].delta)
		}
		if len(videoTr.ctts) > 0 {
			cttsRem--
			for cttsRem == 0 && cttsIdx+1 < len(videoTr.ctts) {
				cttsIdx++
				cttsRem = videoTr.ctts[cttsIdx].count
				cttsOff = videoTr.ctts[cttsIdx].offset
			}
		}
	}

	if len(records) == 0 {
		return nil, false
	}

	sort.Slice(records, func(i, j int) bool {
		return records[i].RelSec < records[j].RelSec
	})
	dedup := make([]KeyframeRecord, 0, len(records)+1)
	for _, r := range records {
		if r.RelSec > durSec {
			continue
		}
		if len(dedup) == 0 || r.RelSec > dedup[len(dedup)-1].RelSec+0.0005 {
			dedup = append(dedup, r)
		}
	}
	if len(dedup) == 0 || dedup[0].RelSec > 0.05 {
		dedup = append([]KeyframeRecord{{RelSec: 0, CumBytes: 0}}, dedup...)
	}

	kfs := make([]float64, len(dedup))
	for i, r := range dedup {
		kfs[i] = r.RelSec
	}

	totalBytes := totalMdatData
	if totalBytes <= 0 {
		totalBytes = fileSize
	}

	info := &MediaInfo{
		FilePath:     absPath,
		FileName:     filepath.Base(absPath),
		FileSize:     fileSize,
		DurationSec:  durSec,
		StartTimeSec: 0,
		VideoCodec:   videoTr.codec,
		Width:        videoTr.width,
		Height:       videoTr.height,
		FPS:          fps,
		TotalBytes:   totalBytes,
		Keyframes:    kfs,
		KFRecords:    dedup,
	}
	if audioTr != nil {
		info.HasAudio = true
		info.AudioCodec = audioTr.codec
	}
	return info, true
}

func walkMP4Boxes(data []byte, fn func(boxType string, payload []byte) bool) bool {
	off := 0
	for off+8 <= len(data) {
		sz := int(binary.BigEndian.Uint32(data[off : off+4]))
		bType := string(data[off+4 : off+8])
		hdr := 8
		if sz == 1 {
			if off+16 > len(data) {
				return false
			}
			sz64 := binary.BigEndian.Uint64(data[off+8 : off+16])
			if sz64 < 16 || sz64 > uint64(len(data)-off) {
				return false
			}
			sz = int(sz64)
			hdr = 16
		} else if sz == 0 {
			sz = len(data) - off
		} else if sz < 8 || off+sz > len(data) {
			return false
		}
		if !fn(bType, data[off+hdr:off+sz]) {
			return false
		}
		off += sz
	}
	return true
}

func parseMP4TimescaleDuration(payload []byte) (uint32, uint64, bool) {
	if len(payload) < 20 {
		return 0, 0, false
	}
	ver := payload[0]
	if ver == 0 {
		ts := binary.BigEndian.Uint32(payload[12:16])
		dur := uint64(binary.BigEndian.Uint32(payload[16:20]))
		return ts, dur, ts > 0
	}
	if ver == 1 && len(payload) >= 32 {
		ts := binary.BigEndian.Uint32(payload[20:24])
		dur := binary.BigEndian.Uint64(payload[24:32])
		return ts, dur, ts > 0
	}
	return 0, 0, false
}

func parseMP4Track(trakPayload []byte, videoOnly bool, tr *mp4TrackData) bool {
	return walkMP4Boxes(trakPayload, func(bType string, payload []byte) bool {
		switch bType {
		case "edts":
			return walkMP4Boxes(payload, func(eb string, ep []byte) bool {
				if eb == "elst" {
					return parseMP4Elst(ep, tr)
				}
				return true
			})
		case "mdia":
			return parseMP4Mdia(payload, videoOnly, tr)
		}
		return true
	})
}

func parseMP4Elst(payload []byte, tr *mp4TrackData) bool {
	if len(payload) < 8 {
		return false
	}
	ver := payload[0]
	cnt := binary.BigEndian.Uint32(payload[4:8])
	tr.hasEdit = true
	tr.editCount = cnt
	if cnt == 0 {
		return true
	}
	if cnt > 1 {
		return true // checked at caller to fall back cleanly
	}
	if ver == 0 {
		if len(payload) < 20 {
			return false
		}
		tr.editMediaT = int64(int32(binary.BigEndian.Uint32(payload[12:16])))
		tr.editRate = int16(binary.BigEndian.Uint16(payload[16:18]))
		return true
	}
	if ver == 1 && len(payload) >= 28 {
		tr.editMediaT = int64(binary.BigEndian.Uint64(payload[16:24]))
		tr.editRate = int16(binary.BigEndian.Uint16(payload[24:26]))
		return true
	}
	return false
}

func parseMP4Mdia(payload []byte, videoOnly bool, tr *mp4TrackData) bool {
	return walkMP4Boxes(payload, func(bType string, bp []byte) bool {
		switch bType {
		case "mdhd":
			ts, dur, ok := parseMP4TimescaleDuration(bp)
			if !ok {
				return false
			}
			tr.timescale = ts
			tr.duration = dur
		case "hdlr":
			if len(bp) >= 12 {
				tr.handler = string(bp[8:12])
			}
		case "minf":
			return walkMP4Boxes(bp, func(mb string, mp []byte) bool {
				if mb == "stbl" {
					return parseMP4Stbl(mp, videoOnly, tr)
				}
				return true
			})
		}
		return true
	})
}

func mapMP4VideoFourCC(fcc string) string {
	switch fcc {
	case "avc1", "avc3":
		return "h264"
	case "hvc1", "hev1":
		return "hevc"
	case "vp09":
		return "vp9"
	case "av01":
		return "av1"
	case "mp4v":
		return "mpeg4"
	default:
		return ""
	}
}

func mapMP4AudioFourCC(fcc string) string {
	switch fcc {
	case "mp4a":
		return "aac"
	case "Opus":
		return "opus"
	case "ac-3":
		return "ac3"
	case "ec-3":
		return "eac3"
	case ".mp3", "mp3 ":
		return "mp3"
	case "alac":
		return "alac"
	case "fLaC":
		return "flac"
	default:
		return ""
	}
}

func parseMP4Stbl(payload []byte, videoOnly bool, tr *mp4TrackData) bool {
	return walkMP4Boxes(payload, func(bType string, bp []byte) bool {
		switch bType {
		case "stsd":
			if len(bp) < 16 {
				return false
			}
			cnt := binary.BigEndian.Uint32(bp[4:8])
			if cnt == 0 {
				return false
			}
			entry := bp[8:]
			if len(entry) < 16 {
				return false
			}
			fcc := string(entry[4:8])
			if tr.handler == "vide" {
				if vc := mapMP4VideoFourCC(fcc); vc != "" {
					tr.codec = vc
				}
				if len(entry) >= 36 {
					tr.width = int(binary.BigEndian.Uint16(entry[32:34]))
					tr.height = int(binary.BigEndian.Uint16(entry[34:36]))
				}
			} else if tr.handler == "soun" {
				if ac := mapMP4AudioFourCC(fcc); ac != "" {
					tr.codec = ac
				}
			}
		case "stts":
			if len(bp) < 8 {
				return false
			}
			cnt := int(binary.BigEndian.Uint32(bp[4:8]))
			if cnt < 0 || 8+cnt*8 > len(bp) {
				return false
			}
			tr.stts = make([]mp4STTSRun, cnt)
			for i := 0; i < cnt; i++ {
				off := 8 + i*8
				tr.stts[i] = mp4STTSRun{
					count: binary.BigEndian.Uint32(bp[off : off+4]),
					delta: binary.BigEndian.Uint32(bp[off+4 : off+8]),
				}
			}
		case "ctts":
			if len(bp) < 8 {
				return false
			}
			ver := bp[0]
			cnt := int(binary.BigEndian.Uint32(bp[4:8]))
			if cnt < 0 || 8+cnt*8 > len(bp) {
				return false
			}
			tr.ctts = make([]mp4CTTSRun, cnt)
			for i := 0; i < cnt; i++ {
				off := 8 + i*8
				sampleCount := binary.BigEndian.Uint32(bp[off : off+4])
				var sOff int64
				if ver == 0 {
					sOff = int64(binary.BigEndian.Uint32(bp[off+4 : off+8]))
				} else {
					sOff = int64(int32(binary.BigEndian.Uint32(bp[off+4 : off+8])))
				}
				tr.ctts[i] = mp4CTTSRun{count: sampleCount, offset: sOff}
			}
		case "stss":
			if len(bp) < 8 {
				return false
			}
			cnt := int(binary.BigEndian.Uint32(bp[4:8]))
			if cnt < 0 || 8+cnt*4 > len(bp) {
				return false
			}
			tr.hasSTSS = true
			tr.stss = make([]uint32, cnt)
			for i := 0; i < cnt; i++ {
				off := 8 + i*4
				tr.stss[i] = binary.BigEndian.Uint32(bp[off : off+4])
			}
		case "stsc":
			if videoOnly {
				return true
			}
			if len(bp) < 8 {
				return false
			}
			cnt := int(binary.BigEndian.Uint32(bp[4:8]))
			if cnt < 0 || 8+cnt*12 > len(bp) {
				return false
			}
			tr.stsc = make([]mp4STSCRun, cnt)
			for i := 0; i < cnt; i++ {
				off := 8 + i*12
				tr.stsc[i] = mp4STSCRun{
					firstChunk:      binary.BigEndian.Uint32(bp[off : off+4]),
					samplesPerChunk: binary.BigEndian.Uint32(bp[off+4 : off+8]),
				}
			}
		case "stsz":
			if videoOnly {
				return true
			}
			if len(bp) < 12 {
				return false
			}
			tr.stszFixed = binary.BigEndian.Uint32(bp[4:8])
			tr.stszCount = binary.BigEndian.Uint32(bp[8:12])
			if tr.stszFixed == 0 {
				cnt := int(tr.stszCount)
				if cnt < 0 || 12+cnt*4 > len(bp) {
					return false
				}
				tr.stszSizes = make([]uint32, cnt)
				for i := 0; i < cnt; i++ {
					off := 12 + i*4
					tr.stszSizes[i] = binary.BigEndian.Uint32(bp[off : off+4])
				}
			}
		case "stco":
			if len(bp) < 8 {
				return false
			}
			cnt := int(binary.BigEndian.Uint32(bp[4:8]))
			if cnt < 0 || 8+cnt*4 > len(bp) {
				return false
			}
			tr.chunkOffs = make([]uint64, cnt)
			for i := 0; i < cnt; i++ {
				off := 8 + i*4
				tr.chunkOffs[i] = uint64(binary.BigEndian.Uint32(bp[off : off+4]))
			}
		case "co64":
			if len(bp) < 8 {
				return false
			}
			cnt := int(binary.BigEndian.Uint32(bp[4:8]))
			if cnt < 0 || 8+cnt*8 > len(bp) {
				return false
			}
			tr.chunkOffs = make([]uint64, cnt)
			for i := 0; i < cnt; i++ {
				off := 8 + i*8
				tr.chunkOffs[i] = binary.BigEndian.Uint64(bp[off : off+8])
			}
		}
		return true
	})
}

type mp4OffsetResolver struct {
	tr            *mp4TrackData
	stscIdx       int
	chunk         uint32
	sampleInChunk uint32
	firstSample   uint64 // 1-based first sample index of current chunk
	chunkByteBase uint64
	inChunkOffset uint64
	curSample     uint64 // 1-based
}

func newMP4OffsetResolver(tr *mp4TrackData) *mp4OffsetResolver {
	return &mp4OffsetResolver{
		tr:            tr,
		chunk:         1,
		firstSample:   1,
		chunkByteBase: tr.chunkOffs[0],
		curSample:     1,
	}
}

func (r *mp4OffsetResolver) offsetForSample(targetSample uint64) (uint64, bool) {
	if targetSample < r.curSample {
		return 0, false
	}
	numChunks := uint32(len(r.tr.chunkOffs))
	for r.curSample < targetSample {
		spc := r.tr.stsc[r.stscIdx].samplesPerChunk
		if spc == 0 {
			return 0, false
		}
		sz := uint64(r.tr.stszFixed)
		if sz == 0 {
			idx := int(r.curSample - 1)
			if idx >= len(r.tr.stszSizes) {
				return 0, false
			}
			sz = uint64(r.tr.stszSizes[idx])
		}
		r.inChunkOffset += sz
		r.sampleInChunk++
		r.curSample++
		if r.sampleInChunk >= spc {
			r.chunk++
			if r.chunk > numChunks {
				if r.curSample == targetSample {
					return 0, false
				}
				return 0, false
			}
			for r.stscIdx+1 < len(r.tr.stsc) && r.chunk >= r.tr.stsc[r.stscIdx+1].firstChunk {
				r.stscIdx++
			}
			r.sampleInChunk = 0
			r.inChunkOffset = 0
			r.chunkByteBase = r.tr.chunkOffs[r.chunk-1]
		}
	}
	sz := uint64(r.tr.stszFixed)
	if sz == 0 {
		idx := int(r.curSample - 1)
		if idx >= len(r.tr.stszSizes) {
			return 0, false
		}
		sz = uint64(r.tr.stszSizes[idx])
	}
	return r.chunkByteBase + r.inChunkOffset + sz, true
}

func formatMP4ProbeSummary(info *MediaInfo) string {
	return fmt.Sprintf("%s %dx%d @ %.2ffps (%d KFs)", info.VideoCodec, info.Width, info.Height, info.FPS, len(info.Keyframes))
}
