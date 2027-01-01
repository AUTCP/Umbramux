package qrcode

import (
	"errors"
	"fmt"
	"strings"
)

type QR struct {
	Version int
	Size    int
	Modules [][]bool
}

type versionSpec struct {
	totalData int
	ecPerBlk  int
	g1Blocks  int
	g1Data    int
	g2Blocks  int
	g2Data    int
	align     []int
}

var specsL = [16]versionSpec{
	{},
	{19, 7, 1, 19, 0, 0, nil},
	{34, 10, 1, 34, 0, 0, []int{6, 18}},
	{55, 15, 1, 55, 0, 0, []int{6, 22}},
	{80, 20, 1, 80, 0, 0, []int{6, 26}},
	{108, 26, 1, 108, 0, 0, []int{6, 30}},
	{136, 18, 2, 68, 0, 0, []int{6, 34}},
	{156, 20, 2, 78, 0, 0, []int{6, 22, 38}},
	{194, 24, 2, 97, 0, 0, []int{6, 24, 42}},
	{232, 30, 2, 116, 0, 0, []int{6, 26, 46}},
	{274, 18, 2, 68, 2, 69, []int{6, 28, 50}},
	{324, 20, 4, 81, 0, 0, []int{6, 30, 54}},
	{370, 24, 2, 92, 2, 93, []int{6, 32, 58}},
	{428, 26, 4, 107, 0, 0, []int{6, 34, 62}},
	{461, 30, 3, 115, 1, 116, []int{6, 26, 46, 66}},
	{523, 22, 5, 87, 1, 88, []int{6, 26, 48, 70}},
}

var (
	gfExp [512]byte
	gfLog [256]byte
)

func init() {
	x := 1
	for i := 0; i < 255; i++ {
		gfExp[i] = byte(x)
		gfLog[x] = byte(i)
		x <<= 1
		if x&0x100 != 0 {
			x ^= 0x11D
		}
	}
	for i := 255; i < 512; i++ {
		gfExp[i] = gfExp[i-255]
	}
}

func gfMul(a, b byte) byte {
	if a == 0 || b == 0 {
		return 0
	}
	return gfExp[int(gfLog[a])+int(gfLog[b])]
}

func rsGeneratorPoly(deg int) []byte {
	poly := []byte{1}
	for i := 0; i < deg; i++ {
		next := make([]byte, len(poly)+1)
		factor := gfExp[i]
		for j, coef := range poly {
			next[j] ^= coef
			next[j+1] ^= gfMul(coef, factor)
		}
		poly = next
	}
	return poly
}

func rsRemainder(data []byte, ecLen int) []byte {
	gen := rsGeneratorPoly(ecLen)
	res := make([]byte, ecLen)
	for _, b := range data {
		factor := b ^ res[0]
		copy(res, res[1:])
		res[ecLen-1] = 0
		for i := 0; i < ecLen; i++ {
			res[i] ^= gfMul(gen[i+1], factor)
		}
	}
	return res
}

func Encode(text string) (*QR, error) {
	payload := []byte(text)
	ver := 0
	for v := 1; v <= 15; v++ {
		countBits := 8
		if v >= 10 {
			countBits = 16
		}
		headerBits := 4 + countBits
		capBytes := (specsL[v].totalData*8 - headerBits) / 8
		if len(payload) <= capBytes {
			ver = v
			break
		}
	}
	if ver == 0 {
		return nil, errors.New("qr payload exceeds maximum supported length (520 bytes)")
	}

	spec := specsL[ver]
	dataCW := buildDataCodewords(payload, ver, spec.totalData)
	stream := interleaveAndAddEC(dataCW, spec)

	size := ver*4 + 17
	base := makeMatrix(size)
	isFunc := makeMatrix(size)

	drawFunctionPatterns(base, isFunc, ver, spec.align)
	placeDataBits(base, isFunc, stream)

	bestMask := 0
	bestPenalty := 1<<30 - 1
	var bestGrid [][]bool
	for mask := 0; mask < 8; mask++ {
		cand := cloneMatrix(base)
		applyMask(cand, isFunc, mask)
		drawFormatBits(cand, mask)
		if ver >= 7 {
			drawVersionBits(cand, ver)
		}
		p := calcPenalty(cand)
		if p < bestPenalty {
			bestPenalty = p
			bestMask = mask
			bestGrid = cand
		}
	}
	_ = bestMask

	return &QR{
		Version: ver,
		Size:    size,
		Modules: bestGrid,
	}, nil
}

func (q *QR) ToTerminal() string {
	const quiet = 2
	total := q.Size + quiet*2
	isDark := func(r, c int) bool {
		rr := r - quiet
		cc := c - quiet
		if rr < 0 || cc < 0 || rr >= q.Size || cc >= q.Size {
			return false
		}
		return q.Modules[rr][cc]
	}

	var b strings.Builder

	for r := 0; r < total; r += 2 {
		for c := 0; c < total; c++ {
			topDark := isDark(r, c)
			botDark := false
			if r+1 < total {
				botDark = isDark(r+1, c)
			}

			switch {
			case topDark && botDark:
				b.WriteString(" ")
			case topDark && !botDark:
				b.WriteString("▄")
			case !topDark && botDark:
				b.WriteString("▀")
			default:
				b.WriteString("█")
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func (q *QR) ToSVG(scale int) string {
	if scale <= 0 {
		scale = 6
	}
	const quiet = 4
	dim := (q.Size + quiet*2) * scale
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" shape-rendering="crispEdges">`, dim, dim, dim, dim)
	b.WriteString(`<rect width="100%" height="100%" fill="#ffffff"/>`)
	b.WriteString(`<path fill="#000000" d="`)
	for r := 0; r < q.Size; r++ {
		for c := 0; c < q.Size; c++ {
			if q.Modules[r][c] {
				x := (c + quiet) * scale
				y := (r + quiet) * scale
				fmt.Fprintf(&b, "M%d,%dh%dv%dh-%dz", x, y, scale, scale, scale)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String()
}

type bitBuffer struct {
	bits []bool
}

func (bb *bitBuffer) appendBits(val uint32, n int) {
	for i := n - 1; i >= 0; i-- {
		bb.bits = append(bb.bits, ((val>>uint(i))&1) != 0)
	}
}

func buildDataCodewords(payload []byte, ver, totalData int) []byte {
	var bb bitBuffer
	bb.appendBits(0b0100, 4)
	countBits := 8
	if ver >= 10 {
		countBits = 16
	}
	bb.appendBits(uint32(len(payload)), countBits)
	for _, b := range payload {
		bb.appendBits(uint32(b), 8)
	}
	maxBits := totalData * 8
	term := maxBits - len(bb.bits)
	if term > 4 {
		term = 4
	}
	bb.appendBits(0, term)
	for len(bb.bits)%8 != 0 {
		bb.bits = append(bb.bits, false)
	}
	out := make([]byte, 0, totalData)
	for i := 0; i < len(bb.bits); i += 8 {
		var cur byte
		for j := 0; j < 8; j++ {
			cur <<= 1
			if bb.bits[i+j] {
				cur |= 1
			}
		}
		out = append(out, cur)
	}
	pad := [2]byte{0xEC, 0x11}
	for i := 0; len(out) < totalData; i++ {
		out = append(out, pad[i%2])
	}
	return out
}

func interleaveAndAddEC(data []byte, spec versionSpec) []byte {
	var dataBlocks [][]byte
	var ecBlocks [][]byte
	offset := 0
	for i := 0; i < spec.g1Blocks; i++ {
		blk := data[offset : offset+spec.g1Data]
		offset += spec.g1Data
		dataBlocks = append(dataBlocks, blk)
		ecBlocks = append(ecBlocks, rsRemainder(blk, spec.ecPerBlk))
	}
	for i := 0; i < spec.g2Blocks; i++ {
		blk := data[offset : offset+spec.g2Data]
		offset += spec.g2Data
		dataBlocks = append(dataBlocks, blk)
		ecBlocks = append(ecBlocks, rsRemainder(blk, spec.ecPerBlk))
	}

	maxDataLen := spec.g1Data
	if spec.g2Data > maxDataLen {
		maxDataLen = spec.g2Data
	}
	var out []byte
	for i := 0; i < maxDataLen; i++ {
		for _, blk := range dataBlocks {
			if i < len(blk) {
				out = append(out, blk[i])
			}
		}
	}
	for i := 0; i < spec.ecPerBlk; i++ {
		for _, ec := range ecBlocks {
			out = append(out, ec[i])
		}
	}
	return out
}

func makeMatrix(n int) [][]bool {
	m := make([][]bool, n)
	for i := range m {
		m[i] = make([]bool, n)
	}
	return m
}

func cloneMatrix(src [][]bool) [][]bool {
	dst := make([][]bool, len(src))
	for i := range src {
		dst[i] = append([]bool(nil), src[i]...)
	}
	return dst
}

func setFunc(grid, isFunc [][]bool, r, c int, dark bool) {
	if r < 0 || c < 0 || r >= len(grid) || c >= len(grid) {
		return
	}
	grid[r][c] = dark
	isFunc[r][c] = true
}

func drawFinder(grid, isFunc [][]bool, top, left int) {
	for dr := -1; dr <= 7; dr++ {
		for dc := -1; dc <= 7; dc++ {
			r, c := top+dr, left+dc
			if r < 0 || c < 0 || r >= len(grid) || c >= len(grid) {
				continue
			}
			dark := false
			if dr >= 0 && dr <= 6 && dc >= 0 && dc <= 6 {
				if dr == 0 || dr == 6 || dc == 0 || dc == 6 || (dr >= 2 && dr <= 4 && dc >= 2 && dc <= 4) {
					dark = true
				}
			}
			setFunc(grid, isFunc, r, c, dark)
		}
	}
}

func drawAlignment(grid, isFunc [][]bool, cr, cc int) {
	for dr := -2; dr <= 2; dr++ {
		for dc := -2; dc <= 2; dc++ {
			dark := dr == -2 || dr == 2 || dc == -2 || dc == 2 || (dr == 0 && dc == 0)
			setFunc(grid, isFunc, cr+dr, cc+dc, dark)
		}
	}
}

func drawFunctionPatterns(grid, isFunc [][]bool, ver int, align []int) {
	n := len(grid)

	for i := 0; i < n; i++ {
		setFunc(grid, isFunc, 6, i, i%2 == 0)
		setFunc(grid, isFunc, i, 6, i%2 == 0)
	}

	drawFinder(grid, isFunc, 0, 0)
	drawFinder(grid, isFunc, 0, n-7)
	drawFinder(grid, isFunc, n-7, 0)

	for _, r := range align {
		for _, c := range align {
			if isFunc[r][c] {
				continue
			}
			drawAlignment(grid, isFunc, r, c)
		}
	}

	for i := 0; i <= 8; i++ {
		if i != 6 {
			isFunc[8][i] = true
			isFunc[i][8] = true
		}
	}
	for i := n - 8; i < n; i++ {
		isFunc[8][i] = true
		isFunc[i][8] = true
	}

	setFunc(grid, isFunc, n-8, 8, true)

	if ver >= 7 {
		for i := 0; i < 6; i++ {
			for j := 0; j < 3; j++ {
				isFunc[i][n-11+j] = true
				isFunc[n-11+j][i] = true
			}
		}
	}
}

func placeDataBits(grid, isFunc [][]bool, data []byte) {
	n := len(grid)
	bitIdx := 0
	totalBits := len(data) * 8
	upward := true
	for col := n - 1; col >= 1; col -= 2 {
		if col == 6 {
			col--
		}
		for i := 0; i < n; i++ {
			row := i
			if upward {
				row = n - 1 - i
			}
			for dx := 0; dx < 2; dx++ {
				c := col - dx
				if isFunc[row][c] {
					continue
				}
				dark := false
				if bitIdx < totalBits {
					dark = ((data[bitIdx/8] >> uint(7-(bitIdx%8))) & 1) != 0
					bitIdx++
				}
				grid[row][c] = dark
			}
		}
		upward = !upward
	}
}

func applyMask(grid, isFunc [][]bool, mask int) {
	n := len(grid)
	for r := 0; r < n; r++ {
		for c := 0; c < n; c++ {
			if isFunc[r][c] {
				continue
			}
			invert := false
			switch mask {
			case 0:
				invert = (r+c)%2 == 0
			case 1:
				invert = r%2 == 0
			case 2:
				invert = c%3 == 0
			case 3:
				invert = (r+c)%3 == 0
			case 4:
				invert = (r/2+c/3)%2 == 0
			case 5:
				invert = (r*c)%2+(r*c)%3 == 0
			case 6:
				invert = ((r*c)%2+(r*c)%3)%2 == 0
			case 7:
				invert = ((r+c)%2+(r*c)%3)%2 == 0
			}
			if invert {
				grid[r][c] = !grid[r][c]
			}
		}
	}
}

func drawFormatBits(grid [][]bool, mask int) {

	data := (0b01 << 3) | mask
	rem := data
	for i := 0; i < 10; i++ {
		rem = (rem << 1) ^ ((rem >> 9) * 0x537)
	}
	bits := ((data << 10) | rem) ^ 0x5412

	n := len(grid)

	for i := 0; i <= 5; i++ {
		grid[8][i] = ((bits >> uint(14-i)) & 1) != 0
	}
	grid[8][7] = ((bits >> 8) & 1) != 0
	grid[8][8] = ((bits >> 7) & 1) != 0
	grid[7][8] = ((bits >> 6) & 1) != 0
	for i := 0; i <= 5; i++ {
		grid[5-i][8] = ((bits >> uint(5-i)) & 1) != 0
	}

	for i := 0; i < 7; i++ {
		grid[n-1-i][8] = ((bits >> uint(14-i)) & 1) != 0
	}
	for i := 0; i < 8; i++ {
		grid[8][n-8+i] = ((bits >> uint(7-i)) & 1) != 0
	}
}

func drawVersionBits(grid [][]bool, ver int) {
	rem := ver
	for i := 0; i < 12; i++ {
		rem = (rem << 1) ^ ((rem >> 11) * 0x1F25)
	}
	bits := (ver << 12) | rem
	n := len(grid)
	for i := 0; i < 18; i++ {
		dark := ((bits >> uint(i)) & 1) != 0
		a := n - 11 + i%3
		b := i / 3
		grid[b][a] = dark
		grid[a][b] = dark
	}
}

func calcPenalty(grid [][]bool) int {
	n := len(grid)
	penalty := 0

	for r := 0; r < n; r++ {
		run := 1
		for c := 1; c < n; c++ {
			if grid[r][c] == grid[r][c-1] {
				run++
				if run == 5 {
					penalty += 3
				} else if run > 5 {
					penalty++
				}
			} else {
				run = 1
			}
		}
	}
	for c := 0; c < n; c++ {
		run := 1
		for r := 1; r < n; r++ {
			if grid[r][c] == grid[r-1][c] {
				run++
				if run == 5 {
					penalty += 3
				} else if run > 5 {
					penalty++
				}
			} else {
				run = 1
			}
		}
	}

	for r := 0; r < n-1; r++ {
		for c := 0; c < n-1; c++ {
			v := grid[r][c]
			if v == grid[r][c+1] && v == grid[r+1][c] && v == grid[r+1][c+1] {
				penalty += 3
			}
		}
	}

	dark := 0
	for r := 0; r < n; r++ {
		for c := 0; c < n; c++ {
			if grid[r][c] {
				dark++
			}
		}
	}
	total := n * n
	k := (abs(dark*20-total*10) + total - 1) / total
	if k > 0 {
		penalty += (k - 1) * 10
	}
	return penalty
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
