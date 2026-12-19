using System;
using System.IO;
using System.Collections.Generic;
using System.Threading;
using System.Diagnostics;
using System.Runtime.InteropServices;
using System.Text;
using System.Linq;

static class Verify{
 internal static bool FailNext;
 static string desk="QCCheck"+Guid.NewGuid().ToString("N");
 static string root;
 [StructLayout(LayoutKind.Sequential,CharSet=CharSet.Unicode)]
 struct SI {public int size;public string reserved,desktop,title; public int x,y,cx,cy,cols,rows,attributes,flags;public ushort show,cb;public IntPtr other,stdin,stdout,stderr;}
 [StructLayout(LayoutKind.Sequential)]
 struct PI {public IntPtr proc,thread;public int pid,tid;}
 [DllImport("kernel32",CharSet=CharSet.Unicode,SetLastError=true)]
 static extern bool CreateProcess(string app,string cmd,IntPtr pa,IntPtr ta,bool inherit,uint flags,IntPtr env,string cwd,ref SI si,out PI pi);
 [DllImport("kernel32")]static extern bool CloseHandle(IntPtr h);
 [DllImport("user32",CharSet=CharSet.Unicode,SetLastError=true)]static extern IntPtr CreateDesktop(string n,IntPtr d,IntPtr m,int f,int a,IntPtr s);
 [DllImport("user32",SetLastError=true)]static extern bool SetThreadDesktop(IntPtr d);
 [DllImport("user32")]static extern IntPtr GetDlgItem(IntPtr h,int id);
 [DllImport("user32",CharSet=CharSet.Unicode)]static extern IntPtr SendMessage(IntPtr w,int msg,int wp,StringBuilder l);
 [DllImport("user32")]static extern bool ShowWindowAsync(IntPtr h,int cmd);
 [DllImport("user32")]static extern bool EnumChildWindows(IntPtr parent,EnumChild cb,IntPtr data);
 delegate bool EnumChild(IntPtr h,IntPtr data);
 [DllImport("user32",CharSet=CharSet.Unicode)]static extern bool PostMessage(IntPtr h,uint msg,IntPtr wp,IntPtr lp);
 static void CheckRelease(){
    string setup=Path.GetFullPath(@".build\v11\QuietClip-1.1-Setup.exe");
    string copy=Path.Combine(root,"QuietClip-1.1-Setup.exe");
    File.Copy(setup,copy);
    using(var proc=LaunchIsolated(new ProcessStartInfo(copy))){
        IntPtr win=IntPtr.Zero;
        try{
            for(int i=0;i<180;i++){
                if(proc.WaitForExit(60))break;
                win=Install.FindWindow(null,"QuietClip 1.1");if(win!=IntPtr.Zero)break;
            }
            Check(win!=IntPtr.Zero&&Install.Owner(win).Id==proc.Id,"production setup window launched");
            Thread.Sleep(400);
            List<string> texts=new List<string>();
            EnumChildWindows(win,delegate(IntPtr h,IntPtr data){
                StringBuilder title=new StringBuilder(512);
                SendMessage(h,13,512,title);
                texts.Add(title.ToString());return true;
            },IntPtr.Zero);
            Check(texts.Contains("Обновить и запустить")&&texts.Contains("Выбрать старую копию"),"production setup displays update for previous release");
        } finally{
            if(win!=IntPtr.Zero&&Install.Owner(win).Id==proc.Id)PostMessage(win,16,IntPtr.Zero,IntPtr.Zero);
            if(!proc.WaitForExit(4000))throw new Exception("Test setup did not close");
        }
    }
 }
 static void Check(bool state,string text){if(!state)throw new Exception(text);Console.WriteLine("OK "+text);}
 internal static Process LaunchIsolated(ProcessStartInfo start){
    if(!Path.GetFullPath(start.FileName).StartsWith(root+Path.DirectorySeparatorChar,StringComparison.OrdinalIgnoreCase))throw new Exception("Test scope");
    var si=new SI{size=Marshal.SizeOf(typeof(SI)),desktop=desk};
    Environment.SetEnvironmentVariable("LOCALAPPDATA",Install.Root);
    Environment.SetEnvironmentVariable("QUIETCLIP_UPDATED",start.EnvironmentVariables["QUIETCLIP_UPDATED"]);
    Environment.SetEnvironmentVariable("QUIETCLIP_RECONNECT",start.EnvironmentVariables["QUIETCLIP_RECONNECT"]);
    PI pi;
    if(!CreateProcess(start.FileName,null,IntPtr.Zero,IntPtr.Zero,false,0,IntPtr.Zero,Path.GetDirectoryName(start.FileName),ref si,out pi))throw new System.ComponentModel.Win32Exception(Marshal.GetLastWin32Error());
    var proc=Process.GetProcessById(pi.pid);CloseHandle(pi.proc);CloseHandle(pi.thread);return proc;
 }
 static string Button(int id){
    var sb=new StringBuilder(160);SendMessage(GetDlgItem(Install.Window(),id),13,160,sb);return sb.ToString();
 }
 static int Main(){
  try{
    IntPtr desktop=CreateDesktop(desk,IntPtr.Zero,IntPtr.Zero,0,0xF01FF,IntPtr.Zero);
    Check(desktop!=IntPtr.Zero&&SetThreadDesktop(desktop)&&Install.Window()==IntPtr.Zero,"test desktop");
    root=Path.GetFullPath(Path.Combine(".build","v11","qa-"+Guid.NewGuid().ToString("N")));
    Install.Root=Path.Combine(root,"Local");
    string old=Path.Combine(root,"Старая папка","QuietClip.exe");
    Directory.CreateDirectory(Path.GetDirectoryName(old));
    string prev=Path.GetFullPath(@".build\unpacked\QuietClip\QuietClip.exe");
    File.Copy(prev,old);
    Check(Install.Hash(old)==Install.Shared,"exact previous release");
    using(var live=LaunchIsolated(new ProcessStartInfo(old))){
        for(int i=0;i<100&&Install.Window()==IntPtr.Zero;i++)Thread.Sleep(60);
        Check(Install.Window()!=IntPtr.Zero&&Install.HasKey(),"old program started in clean profile");
        string key=File.ReadAllText(Path.Combine(Install.Data,"pair.key"));
        ShowWindowAsync(Install.Window(),0);Thread.Sleep(120);
        File.WriteAllText(Install.Marker(old),"done");
        Check(Install.Same(Install.Find(),old),"detect running tray instance");
        CheckRelease();
        Install.Apply(old);
        Check(live.HasExited&&Install.Hash(old)==Build.Hash,"closed and replaced old executable");
        Check(Button(111)=="Инструкция"&&Button(113)=="Свернуть в трей","paired user skipped onboarding");
        Check(key==File.ReadAllText(Path.Combine(Install.Data,"pair.key"))&&File.ReadAllText(Install.Marker(old))=="done","pairing and setup retained");
        Check(Install.Hash(Directory.GetFiles(Path.GetDirectoryName(old),"*.previous").Single())==Install.Shared,"backup");
        int pid=Install.Owner(Install.Window()).Id;
        Install.Apply(old);Check(Install.Owner(Install.Window()).Id==pid,"idempotent update");
        Install.Stop(old);
        Check(Install.Same(Install.Find(),old),"closed program remembered");
        var paths=new List<string>();
        Install.AddRule(paths,Install.Marker(old),"v2.30|Action=Allow|App="+old+"|Name=QuietClip - text from iPhone|");
        Check(paths.Count==1&&paths[0]==old,"portable install lookup");
        string other=Path.Combine(root,"unrelated.exe");
        File.WriteAllText(other,"other program");
        bool denied=false;try{Install.Apply(other);}catch{denied=true;}
        Check(denied&&File.ReadAllText(other)=="other program","foreign file preserved");
        string second=Path.Combine(root,"Second","QuietClip.exe");Directory.CreateDirectory(Path.GetDirectoryName(second));File.Copy(prev,second); File.WriteAllText(Install.Marker(second),"connected");
        FailNext=true;
        bool failure=false;try{Install.Apply(second);}catch{failure=true;}
        Check(failure&&Install.Hash(second)==Install.Shared,"rollback on launch failure");
        Install.Apply(second);
        Check(Button(113)=="Далее","resume incomplete setup");Install.Stop(second);
        Check(Install.NeedsRecovery(Install.DefaultExe),"removed previous folder recovery");
        Install.Apply(Install.DefaultExe);
        Check(Install.HasKey()&&key==File.ReadAllText(Path.Combine(Install.Data,"pair.key"))&&Button(113)=="Настроить сеть","recovery retained key and asked to re-authorize network");
        Install.Stop(Install.DefaultExe);
        Install.Root=Path.Combine(root,"fresh");
        Install.Apply(Install.DefaultExe);
        Check(Button(113)=="Настроить сеть"&&Install.HasKey()&&key!=File.ReadAllText(Path.Combine(Install.Data,"pair.key")),"fresh install has new key and setup");
        Install.Stop(Install.DefaultExe);
    }
    return 0;
  }catch(Exception e){Console.WriteLine(e);return 1;}
  finally{
    if(root!=null && Install.Window()!=IntPtr.Zero){
        using(var p=Install.Owner(Install.Window())){
            if(p!=null&&p.MainModule.FileName.StartsWith(root+Path.DirectorySeparatorChar,StringComparison.OrdinalIgnoreCase)) Install.Stop(p.MainModule.FileName);
        }
    }
  }
 }
}
