#include <windows.h>
#include <stdio.h>
static void window(const char *title){
    HWND h=CreateWindowA("STATIC",title,WS_OVERLAPPEDWINDOW|WS_VISIBLE,10,10,350,200,NULL,NULL,NULL,NULL);
    if(!h)ExitProcess(2);
    DWORD start=GetTickCount();
    while(GetTickCount()-start<2700){
        MSG msg;
        while(PeekMessage(&msg,NULL,0,0,PM_REMOVE)) DispatchMessage(&msg);
        Sleep(20);
    }
    DestroyWindow(h);
}
int WINAPI WinMain(HINSTANCE a,HINSTANCE b,LPSTR c,int d){
    window("QA scene A");
    Sleep(1200);
    window("QA scene B");
    if(GetFileAttributesA("after.txt")!=INVALID_FILE_ATTRIBUTES){
        STARTUPINFOA s={sizeof(s)};
        PROCESS_INFORMATION p;
        char cmd[]=".\\assistant.exe";
        if(!CreateProcessA(".\\assistant.exe",cmd,NULL,NULL,FALSE,0,NULL,NULL,&s,&p))return 3;
        CloseHandle(p.hThread);
        CloseHandle(p.hProcess);
    }
    return 0;
}
