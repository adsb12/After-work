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

const width = 286
const height = 106

var endMinute = 18 * 60
var fontNormal, fontBold, fontBubble uintptr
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
var lavender = rgb(236, 217, 241)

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

// Each letter is one pixel in the hand-drawn character.
var shinChan = [...]string{
	"....oooooooooo.....",
	"...oooooooooooo....",
	"..oooosssssooooo...",
	"..oossssssssssso...",
	".oosooosssooooso...",
	".osooosssssoooso...",
	".ossssssssssssso...",
	".osseeessseeesso...",
	"oosseosssoeossooo.",
	"ossssesssseosssso.",
	"osppssssssssppsoo.",
	".ossssssosssoooo..",
	"..oossssssooo.....",
	"....oooooo........",
	"....orrrrroo......",
	"...orrrrrrrro.....",
	"...sorrrrrros.....",
	"....oyyyyyyo......",
	"....oyyyyyyo......",
	".....osooso.......",
}

type characterFrame struct {
	lift, step int32
	blink, bag bool
}

func frameAt(n int, now time.Time) characterFrame {
	ms := now.UnixMilli()
	switch {
	case n == 0:
		return characterFrame{step: int32(ms/240%2)*2 - 1, bag: true}
	case n <= 10:
		heights := [...]int32{0, 3, 6, 7, 6, 3, 0, 0, 0, 0, 0, 0}
		return characterFrame{lift: heights[(ms/95)%int64(len(heights))]}
	default:
		return characterFrame{blink: ms%4200 >= 3980}
	}
}

var characterColors = map[byte]uintptr{
	'o': rgb(43, 30, 39), 's': rgb(255, 201, 157), 'e': rgb(255, 250, 235),
	'p': rgb(241, 146, 135), 'r': rgb(226, 58, 67), 'y': rgb(255, 216, 83),
}

func drawCharacter(dc uintptr, x, y int32, frame characterFrame) {
	box(dc, x+10, y+65, 42, 3, rose)
	y -= frame.lift
	for row, line := range shinChan {
		for col := 0; col < len(line); col++ {
			pixel := line[col]
			if frame.blink && row >= 7 && row <= 9 && (col >= 4 && col <= 6 || col >= 10 && col <= 12) {
				pixel = 's'
				if row == 9 {
					pixel = 'o'
				}
			}
			if color, ok := characterColors[pixel]; ok {
				box(dc, x+int32(col)*3, y+int32(row)*3, 3, 3, color)
			}
		}
	}
	box(dc, x+14+frame.step, y+60, 10, 4, ink)
	box(dc, x+27-frame.step, y+60, 10, 4, ink)
	if frame.bag {
		box(dc, x+47, y+43, 9, 8, ink)
		box(dc, x+50, y+46, 3, 3, lavender)
		box(dc, x+43, y+49, 17, 13, ink)
		box(dc, x+45, y+51, 13, 9, rgb(156, 107, 78))
		box(dc, x+50, y+54, 4, 2, rgb(255, 216, 83))
	}
}

func sparkle(dc uintptr, x, y int32, color uintptr) {
	box(dc, x+3, y, 3, 9, color)
	box(dc, x, y+3, 9, 3, color)
}
func render(dc uintptr, n int, frame characterFrame) {
	box(dc, 0, 0, width, height, ink)
	box(dc, 2, 2, width-4, height-4, cream)
	box(dc, 2, height-5, width-4, 3, rose)
	box(dc, 10, 12, 77, 59, lavender)
	box(dc, 13, 9, 71, 65, lavender)
	sparkle(dc, 14, 17, rose)
	sparkle(dc, 74, 53, rgb(255, 255, 255))
	drawCharacter(dc, 21, 10, frame)
	title := fmt.Sprintf("퇴근까지  ·  %02d:%02d", endMinute/60, endMinute%60)
	if !demoEnd.IsZero() {
		title = "퇴근 알림 미리보기"
	}
	label(dc, title, 101, 13, fontNormal, plum)
	count := fmt.Sprintf("%d분", n)
	if n == 0 {
		count = "퇴근 완료!"
	}
	label(dc, count, 99, 30, fontBold, ink)
	line := "드래그로 이동  ·  우클릭 설정"
	if n == 1 {
		line = "1분 남았어요! 가방 챙길 시간!"
	} else if n > 0 && n <= 10 {
		line = fmt.Sprintf("%d분 남았어요! 조금만 더!", n)
	} else if n == 0 {
		line = "오늘도 수고했어요! 같이 퇴근해요."
	}
	if n <= 10 {
		box(dc, 10, 78, width-20, 20, rose)
	}
	label(dc, line, 15, 79, fontBubble, ink)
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
	fontNormal = font(14, 600)
	fontBold = font(32, 800)
	fontBubble = font(13, 600)
	name, title := wide("AfterWorkBunnyWidget"), wide("퇴근 토끼")
	instance := call(kernel, "GetModuleHandleW", 0)
	class := windowClass{proc: syscall.NewCallback(wndProc), instance: instance, name: name, cursor: call(user, "LoadCursorW", 0, 32512)}
	class.size = uint32(unsafe.Sizeof(class))
	if call(user, "RegisterClassExW", ptr(&class)) == 0 {
		return
	}
	pos := startPosition()
	hwnd := call(user, "CreateWindowExW", 0x08000088, ptr(name), ptr(title), 0x80000000,
		uintptr(pos.x), uintptr(pos.y), width, height, 0, 0, instance, 0)
	if hwnd == 0 {
		return
	}
	call(user, "ShowWindow", hwnd, 4)
	call(user, "SetTimer", hwnd, 1, 75, 0)
	var msg message
	for int32(call(user, "GetMessageW", ptr(&msg), 0, 0, 0)) > 0 {
		call(user, "TranslateMessage", ptr(&msg))
		call(user, "DispatchMessageW", ptr(&msg))
	}
	for _, f := range []uintptr{fontNormal, fontBold, fontBubble} {
		call(gdi, "DeleteObject", f)
	}
}
