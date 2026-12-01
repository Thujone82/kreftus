//go:build windows

package main

import (
	"encoding/binary"
	"os"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	iphlpapi = syscall.NewLazyDLL("iphlpapi.dll")

	procGetSystemTimes       = kernel32.NewProc("GetSystemTimes")
	procGlobalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
	procGetTickCount64       = kernel32.NewProc("GetTickCount64")
	procGetDiskFreeSpaceExW  = kernel32.NewProc("GetDiskFreeSpaceExW")
	procGetSystemPowerStatus = kernel32.NewProc("GetSystemPowerStatus")

	procGetIfTable2   = iphlpapi.NewProc("GetIfTable2")
	procFreeMibTable  = iphlpapi.NewProc("FreeMibTable")
)

type winFileTime struct {
	LowDateTime  uint32
	HighDateTime uint32
}

func (ft winFileTime) uint64() uint64 {
	return uint64(ft.HighDateTime)<<32 | uint64(ft.LowDateTime)
}

type winMemoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

type winSystemPowerStatus struct {
	ACLineStatus        byte
	BatteryFlag         byte
	BatteryLifePercent  byte
	SystemStatusFlag    byte
	BatteryLifeTime     uint32
	BatteryFullLifeTime uint32
}

const (
	mibIfRow2Size       = 1352
	mibIfTable2RowStart = 8 // uint32 NumEntries + 4 bytes 8-byte alignment padding
	ifTypeLoopback      = 24
	ifTypeTunnel        = 131
	ifOperStatusUp      = 1
)

func collectRawSystemSample() rawSystemSample {
	s := rawSystemSample{
		OSName:    "Windows",
		DiskDrive: "C:",
	}

	// 1. CPU times
	var idleFT, kernFT, userFT winFileTime
	if r, _, _ := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&idleFT)),
		uintptr(unsafe.Pointer(&kernFT)),
		uintptr(unsafe.Pointer(&userFT)),
	); r != 0 {
		s.HasCPU = true
		s.CPUIdle = idleFT.uint64()
		s.CPUKernel = kernFT.uint64()
		s.CPUUser = userFT.uint64()
	}

	// 2. Physical RAM
	var ms winMemoryStatusEx
	ms.Length = uint32(unsafe.Sizeof(ms))
	if r, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&ms))); r != 0 {
		s.MemTotal = ms.TotalPhys
		s.MemAvail = ms.AvailPhys
		if ms.TotalPhys >= ms.AvailPhys {
			s.MemUsed = ms.TotalPhys - ms.AvailPhys
		}
	}

	// 3. System Uptime
	if procGetTickCount64.Find() == nil {
		ticks, _, _ := procGetTickCount64.Call()
		s.UptimeSec = uint64(ticks) / 1000
	}

	// 4. Primary System Drive Disk Usage
	drive := strings.TrimSpace(os.Getenv("SystemDrive"))
	if drive == "" {
		drive = "C:"
	}
	s.DiskDrive = drive
	rootPath := drive + `\`
	if ptr, err := syscall.UTF16PtrFromString(rootPath); err == nil {
		var freeAvail, totalBytes, totalFree uint64
		if r, _, _ := procGetDiskFreeSpaceExW.Call(
			uintptr(unsafe.Pointer(ptr)),
			uintptr(unsafe.Pointer(&freeAvail)),
			uintptr(unsafe.Pointer(&totalBytes)),
			uintptr(unsafe.Pointer(&totalFree)),
		); r != 0 {
			s.DiskTotal = totalBytes
			s.DiskFree = freeAvail
			if totalBytes >= freeAvail {
				s.DiskUsed = totalBytes - freeAvail
			}
		}
	}

	// 5. Battery / Power status
	var ps winSystemPowerStatus
	if r, _, _ := procGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&ps))); r != 0 {
		if ps.BatteryFlag != 128 && ps.BatteryFlag != 255 && ps.BatteryLifePercent <= 100 {
			s.HasBattery = true
			s.BatteryPct = int(ps.BatteryLifePercent)
			s.IsCharging = ps.ACLineStatus == 1 || (ps.BatteryFlag&8) != 0
		}
	}

	// 6. Network Bandwidth via GetIfTable2 (64-bit counters across hardware UP adapters)
	var tablePtr uintptr
	if r, _, _ := procGetIfTable2.Call(uintptr(unsafe.Pointer(&tablePtr))); r == 0 && tablePtr != 0 {
		defer procFreeMibTable.Call(tablePtr)
		numEntries := *(*uint32)(unsafe.Pointer(tablePtr))
		if numEntries > 4096 {
			numEntries = 4096
		}
		var bestName string
		var bestTraffic uint64
		var sumRx, sumTx, maxLink uint64
		var found bool

		for i := uint32(0); i < numEntries; i++ {
			rowAddr := tablePtr + mibIfTable2RowStart + uintptr(i)*mibIfRow2Size
			row := unsafe.Slice((*byte)(unsafe.Pointer(rowAddr)), mibIfRow2Size)

			ifType := binary.LittleEndian.Uint32(row[1128:1132])
			flags := row[1152]
			operStatus := binary.LittleEndian.Uint32(row[1156:1160])

			isHardware := (flags & 0x01) != 0
			isFilter := (flags & 0x02) != 0
			if !isHardware || isFilter || ifType == ifTypeLoopback || ifType == ifTypeTunnel || operStatus != ifOperStatusUp {
				continue
			}

			txLink := binary.LittleEndian.Uint64(row[1192:1200])
			rxLink := binary.LittleEndian.Uint64(row[1200:1208])
			inOctets := binary.LittleEndian.Uint64(row[1208:1216])
			outOctets := binary.LittleEndian.Uint64(row[1280:1288])

			sumRx += inOctets
			sumTx += outOctets
			found = true

			link := rxLink
			if txLink > link {
				link = txLink
			}
			// Guard against bogus ^uint64(0) link speeds on virtual adapters
			if link < 1_000_000_000_000 && link > maxLink {
				maxLink = link
			}

			traffic := inOctets + outOctets
			if traffic >= bestTraffic {
				bestTraffic = traffic
				alias := decodeUTF16Bytes(row[28:542])
				if alias == "" {
					alias = decodeUTF16Bytes(row[542:1056])
				}
				bestName = alias
			}
		}

		if found {
			s.HasNet = true
			s.NetRxBytes = sumRx
			s.NetTxBytes = sumTx
			s.NetLinkBps = maxLink / 8 // convert bits/sec to bytes/sec
			s.NetInterface = bestName
		}
	}

	return s
}

func decodeUTF16Bytes(b []byte) string {
	n := len(b) / 2
	u := make([]uint16, 0, n)
	for i := 0; i < n; i++ {
		v := binary.LittleEndian.Uint16(b[i*2 : i*2+2])
		if v == 0 {
			break
		}
		u = append(u, v)
	}
	return strings.TrimSpace(string(utf16.Decode(u)))
}
