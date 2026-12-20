package main

import "math/bits"

// isValid reports whether placing num (1..9) at (row, col) does not conflict
// with existing digits in the same row, column, or 3x3 box.
func isValid(board *Board, row, col, num int) bool {
	for i := 0; i < 9; i++ {
		if board[row][i] == num || board[i][col] == num {
			return false
		}
	}
	startRow, startCol := (row/3)*3, (col/3)*3
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			if board[startRow+r][startCol+c] == num {
				return false
			}
		}
	}
	return true
}

func buildMasks(board *Board) (rowUsed, colUsed, boxUsed [9]uint16, ok bool) {
	for r := 0; r < 9; r++ {
		for c := 0; c < 9; c++ {
			v := board[r][c]
			if v == 0 {
				continue
			}
			if v < 1 || v > 9 {
				return rowUsed, colUsed, boxUsed, false
			}
			bit := uint16(1 << uint(v))
			b := (r/3)*3 + (c / 3)
			if (rowUsed[r]&bit) != 0 || (colUsed[c]&bit) != 0 || (boxUsed[b]&bit) != 0 {
				return rowUsed, colUsed, boxUsed, false
			}
			rowUsed[r] |= bit
			colUsed[c] |= bit
			boxUsed[b] |= bit
		}
	}
	return rowUsed, colUsed, boxUsed, true
}

func validateInitialBoard(board *Board) bool {
	_, _, _, ok := buildMasks(board)
	return ok
}

// solveSudoku solves board in place using bitmask tracking and Minimum Remaining Values (MRV).
func solveSudoku(board *Board) bool {
	rowUsed, colUsed, boxUsed, ok := buildMasks(board)
	if !ok {
		return false
	}
	return solveMRV(board, &rowUsed, &colUsed, &boxUsed)
}

func solveMRV(board *Board, rowUsed, colUsed, boxUsed *[9]uint16) bool {
	bestR, bestC, bestB := -1, -1, -1
	var bestMask uint16
	bestCount := 10

	for r := 0; r < 9; r++ {
		br := (r / 3) * 3
		ru := rowUsed[r]
		for c := 0; c < 9; c++ {
			if board[r][c] != 0 {
				continue
			}
			b := br + c/3
			avail := uint16(0x3FE) &^ (ru | colUsed[c] | boxUsed[b])
			if avail == 0 {
				return false
			}
			cnt := bits.OnesCount16(avail)
			if cnt < bestCount {
				bestCount = cnt
				bestR, bestC, bestB = r, c, b
				bestMask = avail
				if cnt == 1 {
					goto branch
				}
			}
		}
	}

	if bestR == -1 {
		return true
	}

branch:
	for num := 1; num <= 9; num++ {
		bit := uint16(1 << uint(num))
		if (bestMask & bit) == 0 {
			continue
		}
		board[bestR][bestC] = num
		rowUsed[bestR] |= bit
		colUsed[bestC] |= bit
		boxUsed[bestB] |= bit
		if solveMRV(board, rowUsed, colUsed, boxUsed) {
			return true
		}
		board[bestR][bestC] = 0
		rowUsed[bestR] &^= bit
		colUsed[bestC] &^= bit
		boxUsed[bestB] &^= bit
	}
	return false
}

// countSolutions counts valid completions of board up to limit (e.g., 2 for uniqueness checks).
func countSolutions(board *Board, limit int) int {
	if limit <= 0 {
		return 0
	}
	work := *board
	rowUsed, colUsed, boxUsed, ok := buildMasks(&work)
	if !ok {
		return 0
	}
	count := 0
	var search func()
	search = func() {
		if count >= limit {
			return
		}
		bestR, bestC, bestB := -1, -1, -1
		var bestMask uint16
		bestCount := 10

		for r := 0; r < 9; r++ {
			br := (r / 3) * 3
			ru := rowUsed[r]
			for c := 0; c < 9; c++ {
				if work[r][c] != 0 {
					continue
				}
				b := br + c/3
				avail := uint16(0x3FE) &^ (ru | colUsed[c] | boxUsed[b])
				if avail == 0 {
					return
				}
				cnt := bits.OnesCount16(avail)
				if cnt < bestCount {
					bestCount = cnt
					bestR, bestC, bestB = r, c, b
					bestMask = avail
					if cnt == 1 {
						goto branch
					}
				}
			}
		}

		if bestR == -1 {
			count++
			return
		}

	branch:
		for num := 1; num <= 9; num++ {
			bit := uint16(1 << uint(num))
			if (bestMask & bit) == 0 {
				continue
			}
			work[bestR][bestC] = num
			rowUsed[bestR] |= bit
			colUsed[bestC] |= bit
			boxUsed[bestB] |= bit
			search()
			work[bestR][bestC] = 0
			rowUsed[bestR] &^= bit
			colUsed[bestC] &^= bit
			boxUsed[bestB] &^= bit
			if count >= limit {
				return
			}
		}
	}
	search()
	return count
}

// findConflicts flags every non-zero cell whose digit appears more than once
// in its row, column, or 3x3 box.
func findConflicts(board *Board) [9][9]bool {
	var conflicts [9][9]bool
	var rowCnt, colCnt, boxCnt [9][10]int

	for r := 0; r < 9; r++ {
		for c := 0; c < 9; c++ {
			v := board[r][c]
			if v < 1 || v > 9 {
				continue
			}
			b := (r/3)*3 + (c / 3)
			rowCnt[r][v]++
			colCnt[c][v]++
			boxCnt[b][v]++
		}
	}

	for r := 0; r < 9; r++ {
		for c := 0; c < 9; c++ {
			v := board[r][c]
			if v < 1 || v > 9 {
				continue
			}
			b := (r/3)*3 + (c / 3)
			if rowCnt[r][v] > 1 || colCnt[c][v] > 1 || boxCnt[b][v] > 1 {
				conflicts[r][c] = true
			}
		}
	}
	return conflicts
}
