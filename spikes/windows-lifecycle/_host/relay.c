#define _WIN32_WINNT 0x0601
#include <windows.h>
#include <stdio.h>

// Both processes execute the same image and window sequence. There is no role flag.
static void gate(const char *name) {
    ULONGLONG start = GetTickCount64();
    while (GetFileAttributesA(name) == INVALID_FILE_ATTRIBUTES) {
        if (GetTickCount64() - start > 35000) ExitProcess(4);
        MSG msg;
        while (PeekMessageW(&msg, NULL, 0, 0, PM_REMOVE)) DispatchMessageW(&msg);
        Sleep(25);
    }
}

static HWND scene(void) {
    HWND w = CreateWindowW(L"STATIC", L"Relay", WS_OVERLAPPEDWINDOW | WS_VISIBLE,
                           0, 0, 360, 200, NULL, NULL, NULL, NULL);
    if (!w) ExitProcess(3);
    return w;
}

int WINAPI WinMain(HINSTANCE h, HINSTANCE prev, LPSTR args, int show) {
    BOOL child = lstrcmpA(args, "2") == 0;
    FILE *f = fopen(child ? "second.pid" : "first.pid", "w");
    if (!f) return 2;
    fprintf(f, "%lu", GetCurrentProcessId());
    fclose(f);
    HWND w = scene();
    gate(child ? "hide2" : "hide1");
    DestroyWindow(w);
    gate(child ? "show2" : "show1");
    w = scene();
    gate(child ? "end2" : "end1");
    DestroyWindow(w);
    if (!child) {
        STARTUPINFOW si = {0};
        si.cb = sizeof(si);
        PROCESS_INFORMATION pi;
        WCHAR path[32768], cmd[] = L"entry.exe 2";
        DWORD n = GetModuleFileNameW(NULL, path, 32768);
        if (!n || n >= 32768 || !CreateProcessW(path, cmd, NULL, NULL, FALSE, 0, NULL, NULL, &si, &pi)) return 5;
        CloseHandle(pi.hThread);
        CloseHandle(pi.hProcess);
    }
    return 0;
}
