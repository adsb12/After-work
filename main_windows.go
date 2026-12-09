package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var user = syscall.NewLazyDLL("user32.dll")
var gdi = syscall.NewLazyDLL("gdi32.dll")
var kernel = syscall.NewLazyDLL("kernel32.dll")

//go:uintptrescapes
func call(d *syscall.LazyDLL, name string, args ...uintptr) uintptr {
	result, _, _ := d.NewProc(name).Call(args...)
	return result
}
func wide(s string) *uint16       { p, _ := syscall.UTF16PtrFromString(s); return p }
func ptr[T any](p *T) uintptr     { return uintptr(unsafe.Pointer(p)) }
func rgb(r, g, b uintptr) uintptr { return r | g<<8 | b<<16 }

type rect struct{ left, top, right, bottom int32 }
type point struct{ x, y int32 }
type paint struct {
	dc              uintptr
	erase           int32
	area            rect
	restore, update int32
	reserved        [32]byte
}
type message struct {
	hwnd    uintptr
	id      uint32
	wp, lp  uintptr
	time    uint32
	pos     point
	private uint32
}
type windowClass struct {
	size, style                        uint32
	proc                               uintptr
	classExtra, wndExtra               int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
	smallIcon                          uintptr
}

const width = 252
const height = 143

var endMinute = 18 * 60
var fontBold, fontBubble uintptr
var lastMinutes = -2
var lastFrame characterFrame
var demoEnd time.Time

func configPath(name string) string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "AfterWorkBunny", name)
}
func load() {
	data, err := os.ReadFile(configPath("time.txt"))
	if err != nil {
		return
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err == nil && n >= 0 && n < 1440 {
		endMinute = n
	}
}
func saveConfig(name, value string) error {
	path := configPath(name)
	if path == "" {
		return fmt.Errorf("설정 폴더를 찾을 수 없어요")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(value), 0600)
}

type monitorInfo struct {
	size         uint32
	bounds, work rect
	flags        uint32
}

func primaryPosition() point {
	var work rect
	if call(user, "SystemParametersInfoW", 0x30, 0, ptr(&work), 0) == 0 {
		work.right = int32(call(user, "GetSystemMetrics", 0))
		work.bottom = int32(call(user, "GetSystemMetrics", 1))
	}
	return point{work.right - width - 18, work.bottom - height - 18}
}

func visiblePosition(pos point, monitor uintptr) point {
	info := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if monitor == 0 || call(user, "GetMonitorInfoW", monitor, ptr(&info)) == 0 {
		return primaryPosition()
	}
	return point{
		max(info.work.left, min(pos.x, info.work.right-width)),
		max(info.work.top, min(pos.y, info.work.bottom-height)),
	}
}

func startPosition() point {
	data, err := os.ReadFile(configPath("position.txt"))
	if err == nil {
		var pos point
		if n, err := fmt.Sscan(string(data), &pos.x, &pos.y); n == 2 && err == nil {
			area := rect{pos.x, pos.y, pos.x + width, pos.y + height}
			monitor := call(user, "MonitorFromRect", ptr(&area), 0) // MONITOR_DEFAULTTONULL
			return visiblePosition(pos, monitor)
		}
	}
	return primaryPosition()
}

func fitWindow(hwnd uintptr, save bool) {
	var area rect
	if call(user, "GetWindowRect", hwnd, ptr(&area)) == 0 {
		return
	}
	monitor := call(user, "MonitorFromWindow", hwnd, 2) // MONITOR_DEFAULTTONEAREST
	pos := visiblePosition(point{area.left, area.top}, monitor)
	if pos.x != area.left || pos.y != area.top {
		const noResizeOrActivation = 0x0001 | 0x0004 | 0x0010
		call(user, "SetWindowPos", hwnd, 0, uintptr(pos.x), uintptr(pos.y), 0, 0, noResizeOrActivation)
	}
	if save {
		_ = saveConfig("position.txt", fmt.Sprintf("%d %d", pos.x, pos.y))
	}
}

func remaining(now time.Time) int {
	end := demoEnd
	if end.IsZero() {
		end = time.Date(now.Year(), now.Month(), now.Day(), endMinute/60, endMinute%60, 0, 0, now.Location())
	}
	d := end.Sub(now)
	if d <= 0 {
		return 0
	}
	return int((d + time.Minute - 1) / time.Minute)
}

var ink = rgb(59, 39, 57)
var plum = rgb(102, 63, 95)
var cream = rgb(255, 246, 232)
var rose = rgb(249, 201, 204)
var transparentKey = rgb(255, 0, 255)

func box(dc uintptr, x, y, w, h int32, color uintptr) {
	r := rect{x, y, x + w, y + h}
	brush := call(gdi, "CreateSolidBrush", color)
	call(user, "FillRect", dc, ptr(&r), brush)
	call(gdi, "DeleteObject", brush)
}
func label(dc uintptr, s string, x, y int, font, color uintptr) {
	p := wide(s)
	call(gdi, "SetTextColor", dc, color)
	old := call(gdi, "SelectObject", dc, font)
	call(gdi, "TextOutW", dc, uintptr(x), uintptr(y), ptr(p), uintptr(len(syscall.StringToUTF16(s))-1))
	call(gdi, "SelectObject", dc, old)
}
func font(size, weight int) uintptr {
	p := wide("Malgun Gothic")
	return call(gdi, "CreateFontW", uintptr(-size), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, ptr(p))
}

// The protruding cheek and closer eyebrow make the three-quarter pose asymmetric.
var shinChan = [...]string{
	".......oooooooooooo...........",
	".....oooooooooooooooooo.......",
	"...ooooooooooooooooooooo......",
	"..ooooooooooooosssssssoooo....",
	"..ooooooossssssssssssossso....",
	".ooooosssssoooossssoooooooo...",
	".ooooosssoooooooossoseesoso...",
	".ooooosssosseeesossseeoesso...",
	".ooossssssseeeoesssseeoesso...",
	".oosspssssseeeoessssseesssso..",
	"..oosspssssseeessssssssssssso.",
	"..oossssspppsssssssssosspppsso",
	"...ooossssssssssssooosssssssso",
	".....oossssssssssssssssssssoo.",
	"......oooossssssssssssssoooo..",
	".........oooooooooooooooo.....",
	"........oorrrrrrrrro..........",
	"........ossrrrrrrrss..........",
	"........oorrrrrrrrooo.........",
	"..........oyyyyyyyo...........",
	"..........oyyyyyyyo...........",
}

type characterFrame struct {
	x, lift, step         int32
	blink, bag, sit, left bool
}

func frameAt(n int, now time.Time) characterFrame {
	ms := now.UnixMilli()
	switch {
	case n == 0:
		step := int32(ms / 140 % 40)
		return characterFrame{x: 100 + min(step, 40-step)*2, step: int32(ms/220%2)*2 - 1, bag: true, left: step >= 20}
	case n <= 10:
		heights := [...]int32{0, 3, 6, 9, 6, 3, 0, 0, 0, 0, 0, 0}
		return characterFrame{x: 109, lift: heights[(ms/95)%int64(len(heights))]}
	default:
		cycle := ms % 14000
		switch {
		case cycle < 2000:
			return characterFrame{x: 94 + int32(cycle/80)*2, step: int32(ms/220%2)*2 - 1}
		case cycle < 7000:
			return characterFrame{x: 142, sit: true, blink: ms%4200 >= 3980}
		case cycle < 9000:
			return characterFrame{x: 142 - int32((cycle-7000)/80)*2, step: int32(ms/220%2)*2 - 1, left: true}
		default:
			return characterFrame{x: 94, sit: true, left: true, blink: ms%4200 >= 3980}
		}
	}
}

var characterColors = map[byte]uintptr{
	'o': rgb(43, 30, 39), 's': rgb(255, 201, 157), 'e': rgb(255, 250, 235),
	'p': rgb(241, 146, 135), 'r': rgb(226, 58, 67), 'y': rgb(255, 216, 83),
}

func drawCharacter(dc uintptr, y int32, frame characterFrame) {
	x := frame.x
	y -= frame.lift
	if frame.sit {
		y += 3
	}
	for row, line := range shinChan {
		for col := 0; col < len(line); col++ {
			pixel := line[col]
			if frame.blink {
				switch {
				case row >= 7 && row <= 10 && col >= 11 && col <= 15:
					pixel = 's'
					if row == 9 && col >= 12 && col <= 14 {
						pixel = 'o'
					}
				case row >= 6 && row <= 9 && col >= 20 && col <= 23:
					pixel = 's'
					if row == 8 && col <= 22 {
						pixel = 'o'
					}
				}
			}
			if color, ok := characterColors[pixel]; ok {
				pixelX := int32(col)
				if frame.left {
					pixelX = int32(len(line)-1) - pixelX
				}
				box(dc, x+pixelX*3, y+int32(row)*3, 3, 3, color)
			}
		}
	}
	shoeX := x + 31
	if frame.left {
		shoeX = x + 37
	}
	if frame.sit {
		box(dc, shoeX, y+60, 21, 5, ink)
	} else {
		box(dc, shoeX-1+frame.step, y+61, 10, 5, ink)
		box(dc, shoeX+12-frame.step, y+61, 10, 5, ink)
	}
	if frame.bag {
		if frame.left {
			x += 49
		}
		box(dc, x+11, y+47, 9, 7, ink)
		box(dc, x+14, y+50, 3, 2, cream)
		box(dc, x+8, y+53, 16, 12, ink)
		box(dc, x+10, y+55, 12, 8, rgb(156, 107, 78))
		box(dc, x+14, y+57, 4, 2, rgb(255, 216, 83))
	}
}

func shape(dc uintptr, x, y, w, h, radius int32, color uintptr) {
	brush := call(gdi, "CreateSolidBrush", color)
	oldBrush := call(gdi, "SelectObject", dc, brush)
	oldPen := call(gdi, "SelectObject", dc, call(gdi, "GetStockObject", 8)) // NULL_PEN
	call(gdi, "RoundRect", dc, uintptr(x), uintptr(y), uintptr(x+w), uintptr(y+h), uintptr(radius), uintptr(radius))
	call(gdi, "SelectObject", dc, oldPen)
	call(gdi, "SelectObject", dc, oldBrush)
	call(gdi, "DeleteObject", brush)
}

func render(dc uintptr, n int, frame characterFrame) {
	box(dc, 0, 0, width, height, transparentKey)
	shape(dc, 6, 4, 240, 49, 32, ink)
	fill := cream
	if n <= 10 {
		fill = rose
	}
	shape(dc, 8, 6, 236, 45, 29, fill)
	dotX := frame.x + 42
	shape(dc, dotX, 55, 11, 9, 9, ink)
	shape(dc, dotX+1, 56, 9, 7, 7, fill)
	if frame.lift < 5 {
		shape(dc, dotX+6, 65, 6, 6, 6, ink)
		shape(dc, dotX+7, 66, 4, 4, 4, fill)
	}

	headline := fmt.Sprintf("퇴근까지 %d분", n)
	line := fmt.Sprintf("%02d:%02d 퇴근", endMinute/60, endMinute%60)
	switch {
	case n == 0:
		headline, line = "퇴근 완료!", "오늘도 수고했어요!"
	case n == 1:
		line = "가방 챙길 시간!"
	case n <= 10:
		line = "조금만 더!"
	}

	label(dc, headline, 22, 8, fontBold, ink)
	label(dc, line, 23, 32, fontBubble, plum)
	drawCharacter(dc, 68, frame)
}
func menu(hwnd uintptr) {
	root := call(user, "CreatePopupMenu")
	hours := call(user, "CreatePopupMenu")
	for hh := 0; hh < 24; hh++ {
		minutes := call(user, "CreatePopupMenu")
		for mm := 0; mm < 60; mm++ {
			n := hh*60 + mm
			flags := uintptr(0)
			if n == endMinute {
				flags = 8
			}
			p := wide(fmt.Sprintf("%02d:%02d", hh, mm))
			call(user, "AppendMenuW", minutes, flags, uintptr(n+100), ptr(p))
		}
		p := wide(fmt.Sprintf("%02d시", hh))
		call(user, "AppendMenuW", hours, 16, minutes, ptr(p))
	}
	for _, item := range []struct {
		flags, id uintptr
		s         string
	}{
		{16, hours, "퇴근 시간 설정"}, {0, 4, "10분 전 알림 미리보기"}, {0, 5, "퇴근 완료 미리보기"},
		{0, 6, "현재 시각으로 돌아가기"}, {0x800, 0, ""}, {0, 2, "종료"},
	} {
		p := wide(item.s)
		call(user, "AppendMenuW", root, item.flags, item.id, ptr(p))
	}
	var p point
	call(user, "GetCursorPos", ptr(&p))
	call(user, "SetForegroundWindow", hwnd)
	id := call(user, "TrackPopupMenu", root, 0x182, uintptr(p.x), uintptr(p.y), 0, hwnd, 0)
	call(user, "PostMessageW", hwnd, 0, 0, 0)
	call(user, "DestroyMenu", root)
	switch {
	case id == 2:
		call(user, "DestroyWindow", hwnd)
	case id == 4:
		demoEnd = time.Now().Add(10 * time.Minute)
	case id == 5:
		demoEnd = time.Now()
	case id == 6:
		demoEnd = time.Time{}
	case id >= 100 && id < 1540:
		n := int(id) - 100
		if err := saveConfig("time.txt", strconv.Itoa(n)); err != nil {
			caption, body := wide("퇴근 토끼"), wide("퇴근 시간을 저장할 수 없어요.")
			call(user, "MessageBoxW", hwnd, ptr(body), ptr(caption), 0x30)
		}
		endMinute = n
		demoEnd = time.Time{}
	}
	call(user, "InvalidateRect", hwnd, 0, 0)
}
func wndProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	switch msg {
	case 0x0002:
		call(user, "PostQuitMessage", 0)
		return 0
	case 0x0014:
		return 1
	case 0x0021:
		return 3 // MA_NOACTIVATE
	case 0x0201: // WM_LBUTTONDOWN
		// Let Windows run its native window move loop across the virtual desktop.
		var cursor point
		if call(user, "GetCursorPos", ptr(&cursor)) != 0 {
			packed := uint32(uint16(cursor.x)) | uint32(uint16(cursor.y))<<16
			call(user, "SendMessageW", hwnd, 0x00A1, 2, uintptr(packed)) // WM_NCLBUTTONDOWN, HTCAPTION
		}
		return 0
	case 0x0232: // WM_EXITSIZEMOVE
		fitWindow(hwnd, true)
		return 0
	case 0x007E: // WM_DISPLAYCHANGE
		fitWindow(hwnd, false)
		return 0
	case 0x007B:
		menu(hwnd)
		return 0
	case 0x0113, 0x001E:
		now := time.Now()
		if n := remaining(now); n != lastMinutes || frameAt(n, now) != lastFrame {
			call(user, "InvalidateRect", hwnd, 0, 0)
		}
		return 0
	case 0x000F:
		var p paint
		dc := call(user, "BeginPaint", hwnd, ptr(&p))
		now := time.Now()
		lastMinutes = remaining(now)
		lastFrame = frameAt(lastMinutes, now)
		canvas := call(gdi, "CreateCompatibleDC", dc)
		bitmap := call(gdi, "CreateCompatibleBitmap", dc, width, height)
		if canvas != 0 && bitmap != 0 {
			old := call(gdi, "SelectObject", canvas, bitmap)
			call(gdi, "SetBkMode", canvas, 1)
			render(canvas, lastMinutes, lastFrame)
			call(gdi, "BitBlt", dc, 0, 0, width, height, canvas, 0, 0, 0x00cc0020)
			call(gdi, "SelectObject", canvas, old)
		} else {
			call(gdi, "SetBkMode", dc, 1)
			render(dc, lastMinutes, lastFrame)
		}
		if bitmap != 0 {
			call(gdi, "DeleteObject", bitmap)
		}
		if canvas != 0 {
			call(gdi, "DeleteDC", canvas)
		}
		call(user, "EndPaint", hwnd, ptr(&p))
		return 0
	}
	return call(user, "DefWindowProcW", hwnd, uintptr(msg), wp, lp)
}
func main() {
	runtime.LockOSThread()
	call(user, "SetProcessDPIAware")
	load()
	fontBold = font(21, 800)
	fontBubble = font(13, 600)
	name, title := wide("AfterWorkBunnyWidget"), wide("퇴근 토끼")
	instance := call(kernel, "GetModuleHandleW", 0)
	class := windowClass{proc: syscall.NewCallback(wndProc), instance: instance, name: name, cursor: call(user, "LoadCursorW", 0, 32512)}
	class.size = uint32(unsafe.Sizeof(class))
	if call(user, "RegisterClassExW", ptr(&class)) == 0 {
		return
	}
	pos := startPosition()
	hwnd := call(user, "CreateWindowExW", 0x08080088, ptr(name), ptr(title), 0x80000000,
		uintptr(pos.x), uintptr(pos.y), width, height, 0, 0, instance, 0)
	if hwnd == 0 {
		return
	}
	call(user, "SetLayeredWindowAttributes", hwnd, transparentKey, 0, 1) // LWA_COLORKEY
	call(user, "ShowWindow", hwnd, 4)
	call(user, "SetTimer", hwnd, 1, 75, 0)
	var msg message
	for int32(call(user, "GetMessageW", ptr(&msg), 0, 0, 0)) > 0 {
		call(user, "TranslateMessage", ptr(&msg))
		call(user, "DispatchMessageW", ptr(&msg))
	}
	for _, f := range []uintptr{fontBold, fontBubble} {
		call(gdi, "DeleteObject", f)
	}
}
