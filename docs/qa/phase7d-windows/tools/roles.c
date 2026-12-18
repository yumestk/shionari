#define _WIN32_WINNT 0x0601
#include <windows.h>
static void delay(int n){
    ULONGLONG end=GetTickCount64()+n;
    while(GetTickCount64()<end){
        MSG msg;while(PeekMessage(&msg,0,0,0,PM_REMOVE))DispatchMessage(&msg);
        Sleep(15);
    }
}
static int mode(const char *name){return GetFileAttributesA(name)!=INVALID_FILE_ATTRIBUTES;}
static void child(void){
    STARTUPINFOW s={0};s.cb=sizeof(s); PROCESS_INFORMATION p;
    WCHAR cmd[]=L"game.exe leaf";WCHAR path[32768];GetModuleFileNameW(NULL,path,32768);
    if(!CreateProcessW(path,cmd,0,0,0,0,0,0,&s,&p)) ExitProcess(3);
    CloseHandle(p.hThread);CloseHandle(p.hProcess);
}
int WINAPI WinMain(HINSTANCE a,HINSTANCE b,LPSTR args,int show){
    int leaf=lstrcmpA(args,"leaf")==0;
    if(leaf&&(mode("late")||mode("early"))){delay(mode("late")?8500:14000);return 0;}
    if(!leaf&&mode("handoff")){delay(800);child();return 0;}
    if(!leaf&&mode("early"))child();
    int small=mode("small");
    HWND h=CreateWindowW(L"STATIC",L"Scene",WS_OVERLAPPEDWINDOW|WS_VISIBLE,10,10,small?350:840,small?200:510,NULL,NULL,NULL,NULL);
    if(!h)return 2;
    if(!leaf&&mode("survivor")){
        delay(4400);child();DestroyWindow(h);delay(21300);return 0;
    }
    if(!leaf&&mode("abort")){
        delay(4300);DestroyWindow(h);
        HWND d=CreateWindowW(L"#32770",L"Initialization failed",WS_OVERLAPPEDWINDOW|WS_VISIBLE,10,10,520,310,NULL,NULL,NULL,NULL);
        if(!d)return 3;
        delay(12300);DestroyWindow(d);return 1;
    }
    if(mode("gap")){
        delay(7300);DestroyWindow(h);delay(7300);
        h=CreateWindowW(L"STATIC",L"Scene 2",WS_OVERLAPPEDWINDOW|WS_VISIBLE,10,10,840,510,NULL,NULL,NULL,NULL);
    }
    delay(mode("gap")?2300:8300);
    if(!leaf&&(mode("late")||mode("relay")))child();
    DestroyWindow(h);return 0;
}
