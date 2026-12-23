// サイドボタン連打マクロ for Windows
//
// サイドボタン（戻る/進む）を押しながら左クリックすると自動連打を開始し、
// 右クリック（またはEsc）を押すまで連打を続けます。
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// ---------- Win32 定数 ----------
const (
	whMouseLL    = 14
	whKeyboardLL = 13

	wmDestroy        = 0x0002
	wmClose          = 0x0010
	wmCommand        = 0x0111
	wmCtlColorStatic = 0x0138
	wmSetFont        = 0x0030

	wmKeyDown    = 0x0100
	wmKeyUp      = 0x0101
	wmSysKeyDown = 0x0104
	wmSysKeyUp   = 0x0105

	wmLButtonDown = 0x0201
	wmLButtonUp   = 0x0202
	wmRButtonDown = 0x0204
	wmRButtonUp   = 0x0205
	wmXButtonDown = 0x020B
	wmXButtonUp   = 0x020C

	xButton1 = 1
	xButton2 = 2

	llmhfInjected = 0x00000001
	llkhfInjected = 0x00000010

	vkEscape   = 0x1B
	vkXButton1 = 0x05
	vkXButton2 = 0x06

	mouseEventLeftDown = 0x0002
	mouseEventLeftUp   = 0x0004
	inputMouse         = 0

	wsChild       = 0x40000000
	wsVisible     = 0x10000000
	wsBorder      = 0x00800000
	wsVScroll     = 0x00200000
	wsTabStop     = 0x00010000
	wsCaption     = 0x00C00000
	wsSysMenu     = 0x00080000
	wsMinimizeBox = 0x00020000

	ssCenter        = 0x00000001
	esCenter        = 0x00000001
	esNumber        = 0x00002000
	bsAutoCheckBox  = 0x00000003
	cbsDropDownList = 0x00000003

	cbAddString = 0x0143
	cbSetCurSel = 0x014E
	cbGetCurSel = 0x0147
	bmGetCheck  = 0x00F0
	bmSetCheck  = 0x00F1

	enChange       = 0x0300
	cbnSelChange   = 1
	bnClicked      = 0
	swShow         = 5
	colorWindow    = 5
	idcArrow       = 32512
	idiApplication = 32512
	nullBrush      = 5
	transparent    = 1
	fwNormal       = 400
	fwBold         = 700
	defaultCharset = 1

	errorAlreadyExists = 183
	mbOK               = 0x00000000
	mbIconInformation  = 0x00000040
	mbIconError        = 0x00000010

	extraInfoMarker = 0x4D414352 // "MACR"
)

// コントロールID
const (
	idStatus        = 2001
	idEnabled       = 1001
	idCPS           = 1002
	idSideMode      = 1003
	idSuppressSide  = 1004
	idSuppressRight = 1005
	idSound         = 1006
)

// ---------- Win32 構造体 ----------
type point struct{ X, Y int32 }

type msg struct {
	Hwnd    uintptr
	Message uint32
	_       uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}

type wndClassEx struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type msllHookStruct struct {
	Pt          point
	MouseData   uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

type kbdllHookStruct struct {
	VkCode      uint32
	ScanCode    uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

type mouseInput struct {
	Dx          int32
	Dy          int32
	MouseData   uint32
	DwFlags     uint32
	Time        uint32
	_           uint32
	DwExtraInfo uintptr
}

type input struct {
	Type uint32
	_    uint32
	Mi   mouseInput
}

// ---------- 設定 ----------
type config struct {
	CPS           int  `json:"cps"`
	SideMode      int  `json:"sideMode"` // 0=両方 1=戻る(X1) 2=進む(X2)
	SuppressSide  bool `json:"suppressSide"`
	SuppressRight bool `json:"suppressRightStop"`
	Sound         bool `json:"sound"`
	Enabled       bool `json:"enabled"`
}

var cfg = config{
	CPS:           50,
	SideMode:      0,
	SuppressSide:  true,
	SuppressRight: true,
	Sound:         true,
	Enabled:       true,
}

// ---------- DLL ----------
var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")

	procSetWindowsHookEx    = user32.NewProc("SetWindowsHookExW")
	procCallNextHookEx      = user32.NewProc("CallNextHookEx")
	procUnhookWindowsHookEx = user32.NewProc("UnhookWindowsHookEx")
	procSendInput           = user32.NewProc("SendInput")
	procGetMessage          = user32.NewProc("GetMessageW")
	procTranslateMessage    = user32.NewProc("TranslateMessage")
	procDispatchMessage     = user32.NewProc("DispatchMessageW")
	procPostQuitMessage     = user32.NewProc("PostQuitMessage")
	procRegisterClassEx     = user32.NewProc("RegisterClassExW")
	procCreateWindowEx      = user32.NewProc("CreateWindowExW")
	procDefWindowProc       = user32.NewProc("DefWindowProcW")
	procShowWindow          = user32.NewProc("ShowWindow")
	procUpdateWindow        = user32.NewProc("UpdateWindow")
	procDestroyWindow       = user32.NewProc("DestroyWindow")
	procSetWindowText       = user32.NewProc("SetWindowTextW")
	procGetWindowText       = user32.NewProc("GetWindowTextW")
	procSendMessage         = user32.NewProc("SendMessageW")
	procLoadCursor          = user32.NewProc("LoadCursorW")
	procLoadIcon            = user32.NewProc("LoadIconW")
	procMessageBox          = user32.NewProc("MessageBoxW")
	procSetDpiAwareness     = user32.NewProc("SetProcessDpiAwarenessContext")
	procGetAsyncKeyState    = user32.NewProc("GetAsyncKeyState")

	procGetModuleHandle = kernel32.NewProc("GetModuleHandleW")
	procCreateMutex     = kernel32.NewProc("CreateMutexW")
	procBeep            = kernel32.NewProc("Beep")

	procCreateFont   = gdi32.NewProc("CreateFontW")
	procGetStockObj  = gdi32.NewProc("GetStockObject")
	procSetTextColor = gdi32.NewProc("SetTextColor")
	procSetBkMode    = gdi32.NewProc("SetBkMode")
)

// ---------- 状態 ----------
var (
	hwndMain     uintptr
	hwndStatus   uintptr
	hwndEnabled  uintptr
	hwndCPS      uintptr
	hwndSideMode uintptr
	hwndSupSide  uintptr
	hwndSupRight uintptr
	hwndSound    uintptr

	mouseHook    uintptr
	keyboardHook uintptr

	clicking        atomic.Bool
	currentCPS      atomic.Int32
	sideHeld        = map[uint16]bool{}
	suppressLeftUp  bool
	suppressRightUp bool
	suppressEscUp   bool
	loading         bool

	startCh = make(chan struct{}, 1)
	stopCh  = make(chan struct{}, 1)
)

func utf16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func messageBox(text, caption string, flags uintptr) {
	procMessageBox.Call(0, uintptr(unsafe.Pointer(utf16(text))),
		uintptr(unsafe.Pointer(utf16(caption))), flags)
}

// ---------- 設定ファイル ----------
func configPaths() []string {
	var paths []string
	if exe, err := os.Executable(); err == nil {
		paths = append(paths, filepath.Join(filepath.Dir(exe), "config.json"))
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		paths = append(paths, filepath.Join(appData, "SideButtonAutoClicker", "config.json"))
	}
	return paths
}

func loadConfig() {
	// exe横と%APPDATA%の両方に設定がある場合は、新しい方を読む。
	// （exe横が書き込み不可で%APPDATA%へ保存された場合に、古い設定へ戻らないため）
	best := ""
	var bestTime time.Time
	for _, p := range configPaths() {
		if fi, err := os.Stat(p); err == nil && (best == "" || fi.ModTime().After(bestTime)) {
			best, bestTime = p, fi.ModTime()
		}
	}
	if best != "" {
		if data, err := os.ReadFile(best); err == nil {
			// 欠けた項目は初期値のままにする（部分的なconfig.jsonで
			// 有効/無効などが勝手にfalseへ倒れないため）
			c := cfg
			if json.Unmarshal(data, &c) == nil {
				cfg = c
			}
		}
	}
	if cfg.CPS < 1 || cfg.CPS > 200 {
		cfg.CPS = 50
	}
	if cfg.SideMode < 0 || cfg.SideMode > 2 {
		cfg.SideMode = 0
	}
	currentCPS.Store(int32(cfg.CPS))
}

func saveConfig() {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return
	}
	for _, p := range configPaths() {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			continue
		}
		if os.WriteFile(p, data, 0o644) == nil {
			return
		}
	}
}

// ---------- 連打エンジン ----------
func sendMouse(flags uint32) {
	in := input{Type: inputMouse, Mi: mouseInput{DwFlags: flags, DwExtraInfo: extraInfoMarker}}
	procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

func clickerLoop() {
	for {
		<-startCh
		for clicking.Load() {
			cps := currentCPS.Load()
			if cps < 1 {
				cps = 1
			}
			interval := time.Second / time.Duration(cps)
			hold := 5 * time.Millisecond
			if interval/2 < hold {
				hold = interval / 2
			}
			start := time.Now()
			sendMouse(mouseEventLeftDown)
			time.Sleep(hold)
			sendMouse(mouseEventLeftUp)
			if rest := interval - time.Since(start); rest > 0 {
				// 停止に素早く反応できるよう細かく待つ
				deadline := time.Now().Add(rest)
				for clicking.Load() {
					remain := time.Until(deadline)
					if remain <= 0 {
						break
					}
					if remain > 5*time.Millisecond {
						time.Sleep(5 * time.Millisecond)
					} else {
						time.Sleep(remain)
					}
				}
			}
		}
		select {
		case <-stopCh:
		default:
		}
	}
}

func beep(freq, dur uintptr) {
	if cfg.Sound {
		go procBeep.Call(freq, dur)
	}
}

func startClicking() {
	if clicking.CompareAndSwap(false, true) {
		select {
		case startCh <- struct{}{}:
		default:
		}
		updateStatus()
		beep(880, 60)
	}
}

func stopClicking() {
	if clicking.CompareAndSwap(true, false) {
		select {
		case stopCh <- struct{}{}:
		default:
		}
		updateStatus()
		beep(440, 60)
	}
}

func updateStatus() {
	if hwndStatus == 0 {
		return
	}
	if clicking.Load() {
		procSetWindowText.Call(hwndStatus, uintptr(unsafe.Pointer(utf16("● 連打中！（右クリックで停止）"))))
		procSetWindowText.Call(hwndMain, uintptr(unsafe.Pointer(utf16("● 連打中 - サイドボタン連打マクロ"))))
	} else if cfg.Enabled {
		procSetWindowText.Call(hwndStatus, uintptr(unsafe.Pointer(utf16("待機中"))))
		procSetWindowText.Call(hwndMain, uintptr(unsafe.Pointer(utf16("サイドボタン連打マクロ"))))
	} else {
		procSetWindowText.Call(hwndStatus, uintptr(unsafe.Pointer(utf16("無効"))))
		procSetWindowText.Call(hwndMain, uintptr(unsafe.Pointer(utf16("サイドボタン連打マクロ"))))
	}
}

// ---------- フック ----------
func sideSelected(id uint16) bool {
	switch cfg.SideMode {
	case 1:
		return id == xButton1
	case 2:
		return id == xButton2
	default:
		return id == xButton1 || id == xButton2
	}
}

// sidePhysicallyHeld はサイドボタンの物理的な押下状態を返す。
func sidePhysicallyHeld(id uint16) bool {
	vk := uintptr(vkXButton1)
	if id == xButton2 {
		vk = vkXButton2
	}
	r, _, _ := procGetAsyncKeyState.Call(vk)
	return r&0x8000 != 0
}

func anySideHeld() bool {
	for id, held := range sideHeld {
		if !held || !sideSelected(id) {
			continue
		}
		// ロック画面やUACのセキュアデスクトップでボタンを離すと
		// XButtonUpをフックで受け取れず、sideHeldがtrueのまま残る。
		// そのまま次の通常左クリックで連打が始まらないよう、
		// 物理状態と食い違う記録はここで捨てる。
		if !sidePhysicallyHeld(id) {
			sideHeld[id] = false
			continue
		}
		return true
	}
	return false
}

func mouseHookProc(nCode int32, wParam, lParam uintptr) uintptr {
	if nCode >= 0 && cfg.Enabled {
		info := (*msllHookStruct)(unsafe.Pointer(lParam))
		if info.Flags&llmhfInjected == 0 { // 自分が送った合成クリックは無視
			switch wParam {
			case wmXButtonDown, wmXButtonUp:
				id := uint16(info.MouseData >> 16)
				if sideSelected(id) {
					sideHeld[id] = wParam == wmXButtonDown
					if cfg.SuppressSide {
						return 1
					}
				}
			case wmLButtonDown:
				if anySideHeld() {
					// トリガーのクリック自体は連打に置き換える
					suppressLeftUp = true
					startClicking()
					return 1
				}
			case wmLButtonUp:
				if suppressLeftUp {
					suppressLeftUp = false
					return 1
				}
			case wmRButtonDown:
				if clicking.Load() {
					stopClicking()
					if cfg.SuppressRight {
						suppressRightUp = true
						return 1
					}
				}
			case wmRButtonUp:
				if suppressRightUp {
					suppressRightUp = false
					return 1
				}
			}
		}
	}
	ret, _, _ := procCallNextHookEx.Call(mouseHook, uintptr(nCode), wParam, lParam)
	return ret
}

func keyboardHookProc(nCode int32, wParam, lParam uintptr) uintptr {
	if nCode >= 0 && cfg.Enabled {
		info := (*kbdllHookStruct)(unsafe.Pointer(lParam))
		if info.Flags&llkhfInjected == 0 && info.VkCode == vkEscape {
			if (wParam == wmKeyDown || wParam == wmSysKeyDown) && clicking.Load() {
				stopClicking()
				suppressEscUp = true
				return 1
			}
			if (wParam == wmKeyUp || wParam == wmSysKeyUp) && suppressEscUp {
				suppressEscUp = false
				return 1
			}
		}
	}
	ret, _, _ := procCallNextHookEx.Call(keyboardHook, uintptr(nCode), wParam, lParam)
	return ret
}

// ---------- GUI ----------
func createControl(class, text string, style uintptr, x, y, w, h int, id uintptr, font uintptr) uintptr {
	hwnd, _, _ := procCreateWindowEx.Call(
		0,
		uintptr(unsafe.Pointer(utf16(class))),
		uintptr(unsafe.Pointer(utf16(text))),
		style,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		hwndMain, id, 0, 0,
	)
	if hwnd != 0 && font != 0 {
		procSendMessage.Call(hwnd, wmSetFont, font, 1)
	}
	return hwnd
}

func makeFont(height int, weight uintptr) uintptr {
	f, _, _ := procCreateFont.Call(
		uintptr(height), 0, 0, 0, weight,
		0, 0, 0, defaultCharset, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(utf16("Yu Gothic UI"))),
	)
	return f
}

func setCheck(hwnd uintptr, checked bool) {
	v := uintptr(0)
	if checked {
		v = 1
	}
	procSendMessage.Call(hwnd, bmSetCheck, v, 0)
}

func getCheck(hwnd uintptr) bool {
	r, _, _ := procSendMessage.Call(hwnd, bmGetCheck, 0, 0)
	return r == 1
}

func getText(hwnd uintptr) string {
	buf := make([]uint16, 64)
	n, _, _ := procGetWindowText.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

func onCommand(id, code uintptr) {
	if loading {
		return
	}
	switch id {
	case idEnabled:
		if code == bnClicked {
			cfg.Enabled = getCheck(hwndEnabled)
			if !cfg.Enabled {
				stopClicking()
				sideHeld = map[uint16]bool{}
			}
			updateStatus()
			saveConfig()
		}
	case idCPS:
		if code == enChange {
			if v, err := strconv.Atoi(getText(hwndCPS)); err == nil && v >= 1 && v <= 200 {
				cfg.CPS = v
				currentCPS.Store(int32(v))
				saveConfig()
			}
		}
	case idSideMode:
		if code == cbnSelChange {
			r, _, _ := procSendMessage.Call(hwndSideMode, cbGetCurSel, 0, 0)
			cfg.SideMode = int(r)
			sideHeld = map[uint16]bool{}
			saveConfig()
		}
	case idSuppressSide:
		if code == bnClicked {
			cfg.SuppressSide = getCheck(hwndSupSide)
			saveConfig()
		}
	case idSuppressRight:
		if code == bnClicked {
			cfg.SuppressRight = getCheck(hwndSupRight)
			saveConfig()
		}
	case idSound:
		if code == bnClicked {
			cfg.Sound = getCheck(hwndSound)
			saveConfig()
		}
	}
}

func wndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmCommand:
		onCommand(wParam&0xFFFF, wParam>>16)
		return 0
	case wmCtlColorStatic:
		if lParam == hwndStatus {
			color := uintptr(0x00808080) // グレー
			if clicking.Load() {
				color = 0x000000FF // 赤 (BGR)
			} else if cfg.Enabled {
				color = 0x00008000 // 緑 (BGR)
			}
			procSetTextColor.Call(wParam, color)
			procSetBkMode.Call(wParam, transparent)
			brush, _, _ := procGetStockObj.Call(nullBrush)
			return brush
		}
	case wmClose:
		saveConfig()
		procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		stopClicking()
		if mouseHook != 0 {
			procUnhookWindowsHookEx.Call(mouseHook)
		}
		if keyboardHook != 0 {
			procUnhookWindowsHookEx.Call(keyboardHook)
		}
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProc.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}

func main() {
	runtime.LockOSThread()

	// 二重起動防止
	_, _, errno := procCreateMutex.Call(0, 1,
		uintptr(unsafe.Pointer(utf16("SideButtonAutoClickerMutex"))))
	if errno == syscall.Errno(errorAlreadyExists) {
		messageBox("すでに起動しています。", "サイドボタン連打マクロ", mbOK|mbIconInformation)
		return
	}

	// Per-Monitor DPI awareness v2（失敗しても続行）
	procSetDpiAwareness.Call(uintptr(0xFFFFFFFFFFFFFFFC)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)

	loadConfig()
	go clickerLoop()

	hInstance, _, _ := procGetModuleHandle.Call(0)
	className := utf16("SideButtonAutoClickerWindow")
	cursor, _, _ := procLoadCursor.Call(0, idcArrow)
	icon, _, _ := procLoadIcon.Call(0, idiApplication)

	wc := wndClassEx{
		CbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		LpfnWndProc:   syscall.NewCallback(wndProc),
		HInstance:     hInstance,
		HIcon:         icon,
		HCursor:       cursor,
		HbrBackground: colorWindow + 1,
		LpszClassName: className,
		HIconSm:       icon,
	}
	if r, _, _ := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		messageBox("ウィンドウの初期化に失敗しました。", "エラー", mbOK|mbIconError)
		return
	}

	hwnd, _, _ := procCreateWindowEx.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(utf16("サイドボタン連打マクロ"))),
		wsCaption|wsSysMenu|wsMinimizeBox,
		0x80000000, 0x80000000, 430, 400, // CW_USEDEFAULT
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		messageBox("ウィンドウの作成に失敗しました。", "エラー", mbOK|mbIconError)
		return
	}
	hwndMain = hwnd

	font := makeFont(-16, fwNormal)
	fontStatus := makeFont(-22, fwBold)
	fontSmall := makeFont(-13, fwNormal)
	child := uintptr(wsChild | wsVisible)

	loading = true
	hwndStatus = createControl("STATIC", "待機中", child|ssCenter, 20, 14, 374, 32, idStatus, fontStatus)
	createControl("STATIC", "サイドボタンを押しながら左クリックで連打開始\n右クリック（またはEsc）で停止",
		child|ssCenter, 20, 50, 374, 44, 0, font)
	hwndEnabled = createControl("BUTTON", "有効", child|wsTabStop|bsAutoCheckBox, 24, 104, 120, 24, idEnabled, font)

	createControl("STATIC", "連打速度", child, 24, 138, 90, 24, 0, font)
	hwndCPS = createControl("EDIT", strconv.Itoa(cfg.CPS),
		child|wsBorder|wsTabStop|esNumber|esCenter, 120, 134, 64, 26, idCPS, font)
	createControl("STATIC", "回/秒（1〜200）", child, 192, 138, 160, 24, 0, font)

	createControl("STATIC", "サイドボタン", child, 24, 174, 90, 24, 0, font)
	hwndSideMode = createControl("COMBOBOX", "",
		child|wsTabStop|wsVScroll|cbsDropDownList, 120, 170, 200, 120, idSideMode, font)
	for _, s := range []string{"両方（戻る・進む）", "戻るボタン (X1)", "進むボタン (X2)"} {
		procSendMessage.Call(hwndSideMode, cbAddString, 0, uintptr(unsafe.Pointer(utf16(s))))
	}
	procSendMessage.Call(hwndSideMode, cbSetCurSel, uintptr(cfg.SideMode), 0)

	hwndSupSide = createControl("BUTTON", "サイドボタンの通常動作（戻る/進む）を無効化",
		child|wsTabStop|bsAutoCheckBox, 24, 208, 370, 24, idSuppressSide, font)
	hwndSupRight = createControl("BUTTON", "停止時の右クリックを無効化（メニューを開かない）",
		child|wsTabStop|bsAutoCheckBox, 24, 238, 370, 24, idSuppressRight, font)
	hwndSound = createControl("BUTTON", "開始/停止時に音を鳴らす",
		child|wsTabStop|bsAutoCheckBox, 24, 268, 370, 24, idSound, font)

	createControl("STATIC", "最小化しても動作します。終了はウィンドウを閉じてください。",
		child|ssCenter, 20, 308, 374, 22, 0, fontSmall)

	setCheck(hwndEnabled, cfg.Enabled)
	setCheck(hwndSupSide, cfg.SuppressSide)
	setCheck(hwndSupRight, cfg.SuppressRight)
	setCheck(hwndSound, cfg.Sound)
	loading = false
	updateStatus()

	// グローバルフック設置
	mouseHook, _, _ = procSetWindowsHookEx.Call(whMouseLL,
		syscall.NewCallback(mouseHookProc), hInstance, 0)
	keyboardHook, _, _ = procSetWindowsHookEx.Call(whKeyboardLL,
		syscall.NewCallback(keyboardHookProc), hInstance, 0)
	if mouseHook == 0 {
		messageBox("マウスフックの設置に失敗しました。", "エラー", mbOK|mbIconError)
		return
	}

	procShowWindow.Call(hwndMain, swShow)
	procUpdateWindow.Call(hwndMain)

	var m msg
	for {
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}
