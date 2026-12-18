package notice

import "golang.org/x/sys/windows"

func Message(message string, failed bool) {
	flags := uint32(windows.MB_ICONINFORMATION | windows.MB_SETFOREGROUND)
	if failed {
		flags = windows.MB_ICONERROR | windows.MB_SETFOREGROUND
	}
	text, _ := windows.UTF16PtrFromString(message)
	title, _ := windows.UTF16PtrFromString("潮鸣 · Windows Beta")
	windows.MessageBox(0, text, title, flags)
}

func ConfirmNew() bool {
	text, _ := windows.UTF16PtrFromString("程序旁没有找到 ShionariData 或 CoastLibrary。\n\n如果你是从上一版升级，请选「否」，把新程序放回原目录。\n\n要在这里创建一个新的空收藏馆吗？")
	title, _ := windows.UTF16PtrFromString("潮鸣 · 创建收藏馆")
	result, err := windows.MessageBox(0, text, title, windows.MB_YESNO|windows.MB_DEFBUTTON2|windows.MB_ICONQUESTION|windows.MB_SETFOREGROUND)
	const idYes = 6
	return err == nil && result == idYes
}
