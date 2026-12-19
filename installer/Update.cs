using System;
using System.IO;
using System.Text;
using System.Threading;
using System.Security.Cryptography;
using System.Diagnostics;
using System.Collections.Generic;
using System.Drawing;
using System.Reflection;
using System.Runtime.InteropServices;
using System.Windows.Forms;

[assembly: AssemblyTitle("QuietClip 1.1")]
[assembly: AssemblyProduct("QuietClip")]
[assembly: AssemblyVersion("1.1.0.0")]

internal static class Install {
    [DllImport("user32.dll",CharSet=CharSet.Unicode)] internal static extern IntPtr FindWindow(string cls,string title);
    [DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr h,out uint id);
    [DllImport("user32.dll",CharSet=CharSet.Unicode)] static extern bool PostMessage(IntPtr h,uint msg,IntPtr wp,IntPtr lp);
    [DllImport("user32.dll")] static extern bool ShowWindowAsync(IntPtr h,int cmd);
    [DllImport("user32.dll")] static extern bool SetForegroundWindow(IntPtr h);
    internal static string Root=Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData);
    internal static string Data {get{return Path.Combine(Root,"QuietClip");}}
    internal static string DefaultExe {get{return Path.Combine(Root,"Programs","QuietClip","QuietClip.exe");}}
    internal static string Record {get{return Path.Combine(Data,"installed-path.txt");}}
    internal const string Shared="9026EE0995DEF55B51868108EA123406E11373D4A5485EC77605001E8EB0E27C";
    internal const string Personal="D303F935D0916DCD8B5706C3BF632D8720BB94952A97C47890323CF409F15F08";
    static readonly HashSet<string> Known=new HashSet<string>{
        Shared, Personal, "5D873DCFACB4310F37FAA3E694F8E96CAB3E6774C94F2CF8ED8F37CA25437954",
        "A0ACECA273B1DC364C1F61F31BFB30D0741EEA1CB570DAFF0CD267F97B4EC020", Build.Hash
    };
    static string Hex(byte[] value){return BitConverter.ToString(value).Replace("-","");}
    internal static string Hash(string path){
        using(var file=File.OpenRead(path))using(var sha=SHA256.Create())return Hex(sha.ComputeHash(file));
    }
    internal static string Marker(string path){
        using(var sha=SHA256.Create()){
            string id=Hex(sha.ComputeHash(Encoding.UTF8.GetBytes(Path.GetFullPath(path).ToLowerInvariant()))).Substring(0,16).ToLowerInvariant();
            return Path.Combine(Data,"setup-"+id+".txt");
        }
    }
    static bool Link(string path){return (File.GetAttributes(path)&FileAttributes.ReparsePoint)!=0;}
    internal static bool Local(string path){
        if(String.IsNullOrEmpty(path)||path.Length<4||path[1]!=':'||path[2]!='\\'||path.IndexOf(':',2)>=0)return false;
        string dir=Path.GetDirectoryName(Path.GetFullPath(path));
        if(new DriveInfo(path.Substring(0,3)).DriveType!=DriveType.Fixed)return false;
        while(!String.IsNullOrEmpty(dir)){
            if(Directory.Exists(dir)&&Link(dir))return false;
            dir=Path.GetDirectoryName(dir);
        }
        return !File.Exists(path)||!Link(path);
    }
    internal static bool Valid(string path){
        try {
            if(!Local(path)||!Path.GetExtension(path).Equals(".exe",StringComparison.OrdinalIgnoreCase)||!File.Exists(path))return false;
            long len=new FileInfo(path).Length;
            return len>5000000 && len<12000000 && Known.Contains(Hash(path));
        }catch{return false;}
    }
    internal static bool Same(string a,string b){return String.Equals(a,b,StringComparison.OrdinalIgnoreCase);}
    public static bool HasKey(){
        try{
            string k=Path.Combine(Data,"pair.key");
            return File.Exists(k)&&new FileInfo(k).Length==32&&!Link(k)&&System.Text.RegularExpressions.Regex.IsMatch(File.ReadAllText(k),"^[a-fA-F0-9]{32}$");
        }catch{return false;}
    }
    static string Read(string path){
        try{if(File.Exists(path)&&!Link(path)&&new FileInfo(path).Length<4096)return File.ReadAllText(path).Trim();}
        catch{}
        return "";
    }
    internal static bool HadSetup(){
        if(!Directory.Exists(Data))return false;
        foreach(string f in Directory.GetFiles(Data,"setup-????????????????.txt"))
            if(Read(f)=="done")return true;
        return false;
    }
    internal static IntPtr Window(){return FindWindow("QuietClip.Local.v1","QuietClip");}
    internal static Process Owner(IntPtr w){
        uint pid;
        if(w==IntPtr.Zero||GetWindowThreadProcessId(w,out pid)==0||pid==0)return null;
        return Process.GetProcessById((int)pid);
    }
    static string Running(){
        IntPtr w=Window();
        if(w==IntPtr.Zero)return null;
        using(var process=Owner(w)){
            if(process==null)return null;
            string file=process.MainModule.FileName;
            if(!Valid(file))throw new Exception("Запущена другая сборка QuietClip. Я оставил её без изменений. Закрой её и выбери прежнюю копию вручную.");
            return file;
        }
    }
    static void Add(List<string> paths,string file){
        if(String.IsNullOrEmpty(file)||paths.Exists(x=>Same(x,file)))return;
        if(Valid(file))paths.Add(Path.GetFullPath(file));
    }
    internal static string Find(){
        string live=Running();
        if(live!=null)return live;
        string last=Read(Record);
        if(Valid(last))return last;
        if(Valid(DefaultExe))return DefaultExe;
        var found=new List<string>();
        // Previous portable builds stored only a path hash. Recover the exact
        // program path from their own firewall rules, never from an arbitrary EXE.
        if(Directory.Exists(Data)){
            try{
                using(var rules=Microsoft.Win32.Registry.LocalMachine.OpenSubKey(@"SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy\FirewallRules",false)){
                foreach(string file in Directory.GetFiles(Data,"setup-????????????????.txt")){
                    string prefix="QuietClip-"+Path.GetFileNameWithoutExtension(file).Substring(6);
                    foreach(string suffix in new[]{"-Text","-Discovery"}){
                        try{
                            AddRule(found,file,rules.GetValue(prefix+suffix) as string);
                        }catch{}
                    }
                }
                }
            }catch{}
        }
#if !QA
        if(HasKey()&&found.Count==0){
            string home=Environment.GetFolderPath(Environment.SpecialFolder.UserProfile);
            foreach(string parent in new[]{Path.GetDirectoryName(Application.ExecutablePath),Path.Combine(home,"Downloads"),Environment.GetFolderPath(Environment.SpecialFolder.DesktopDirectory),Environment.GetFolderPath(Environment.SpecialFolder.MyDocuments)}){
                if(String.IsNullOrEmpty(parent))continue;
                foreach(string relative in new[]{"QuietClip.exe",@"QuietClip\QuietClip.exe",@"QuietClip-Windows-x64\QuietClip\QuietClip.exe",@"QuietClip-Windows-x64\QuietClip.exe"}){
                    string f=Path.Combine(parent,relative);
                    if(File.Exists(Marker(f)))Add(found,f);
                }
            }
        }
#endif
        if(found.Count==1)return found[0];
        if(found.Count>1)throw new Exception("Найдено несколько копий. Запусти привычную версию QuietClip и снова открой обновление.");
        return DefaultExe;
    }
    internal static void AddRule(List<string> paths,string file,string rule){
        if(String.IsNullOrEmpty(rule))return;
        foreach(string value in rule.Split('|')){
            if(!value.StartsWith("App=",StringComparison.OrdinalIgnoreCase))continue;
            string path=Environment.ExpandEnvironmentVariables(value.Substring(4));
            if(Local(path)&&Same(Marker(path),file))Add(paths,path);
        }
    }
    internal static bool NeedsRecovery(string target){
        return HasKey() && Read(Marker(target))=="" && HadSetup();
    }
    internal static void Stop(string target){
        var w=Window();if(w==IntPtr.Zero)return;
        using(Process p=Owner(w)){
            if(p==null)return;
            if(!Same(target,p.MainModule.FileName)||!Valid(target))
                throw new Exception("Другая копия QuietClip уже открыта. Закрой её и повтори установку.");
            if(!PostMessage(w,0x10,IntPtr.Zero,IntPtr.Zero)||!p.WaitForExit(7000))
                throw new Exception("QuietClip пока занят. Заверши настройку сети или закрой программу и попробуй снова.");
        }
    }
    static bool Launch(string path,bool updated,bool restore){
        var start=new ProcessStartInfo(path){WorkingDirectory=Path.GetDirectoryName(path),UseShellExecute=false};
        start.EnvironmentVariables["QUIETCLIP_UPDATED"]=updated?"1":"0";
        start.EnvironmentVariables["QUIETCLIP_RECONNECT"]=restore?"1":"0";
#if QA
        if(Verify.FailNext){ Verify.FailNext=false; return false; }
        using(var p=Verify.LaunchIsolated(start)){
#else
        using(var p=Process.Start(start)){
#endif
            for(int i=0;i<200;i++){
                if(p.WaitForExit(60))return false;
                uint owner;
                IntPtr w=Window();
                if(w!=IntPtr.Zero&&GetWindowThreadProcessId(w,out owner)!=0&&owner==p.Id){
                    if(!p.WaitForExit(400))return true;
                    return false;
                }
            }
            throw new Exception("QuietClip запускается дольше обычного. Предыдущий файл сохранён. Проверь окно программы.");
        }
    }
    static void Shortcut(string target){
#if !QA
        string link=Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.Programs),"QuietClip.lnk");
        if(File.Exists(link))return;
        dynamic shell=Activator.CreateInstance(Type.GetTypeFromProgID("WScript.Shell"));
        dynamic item=shell.CreateShortcut(link);
        item.TargetPath=target;item.WorkingDirectory=Path.GetDirectoryName(target);
        item.Description="Буфер с iPhone";item.Save();
#endif
    }
    static void Register(string target){
        try {
            Directory.CreateDirectory(Data);
            if(Local(Record)){
                string temp=Path.Combine(Data,"install-"+Guid.NewGuid().ToString("N")+".tmp");
                File.WriteAllText(temp,target);
                if(File.Exists(Record))File.Replace(temp,Record,null);else File.Move(temp,Record);
            }
        }catch{}
        try{Shortcut(target);}catch{}
    }
    internal static void Apply(string target){
        if(!Local(target)||!Local(Record))throw new Exception("Выбери обычную локальную папку без ссылок или перенаправлений.");
        bool exists=File.Exists(target);
        if(exists&&!Valid(target))throw new Exception("Неизвестный файл. Его содержимое не изменено. Выбери QuietClip.exe из прошлой сборки.");
        if(!exists&&!Same(target,DefaultExe))throw new Exception("Старая папка переместилась. Запусти установщик повторно.");
        string old=exists?Hash(target):"";
        bool resume=NeedsRecovery(target);
        bool running=Window()!=IntPtr.Zero;
        if(running&&!Same(Running(),target))throw new Exception("Уже запущена другая копия QuietClip. Сначала закрой её.");
        if(old==Build.Hash){
            if(running){ShowWindowAsync(Window(),9);SetForegroundWindow(Window());}
            else if(!Launch(target,false,resume))throw new Exception("Не удалось запустить QuietClip.");
            Register(target);
            return;
        }
        if(!exists)Directory.CreateDirectory(Path.GetDirectoryName(target));
        string suffix="."+Guid.NewGuid().ToString("N");
        string staged=target+suffix+".tmp";
        string backup=target+suffix+".previous";
        bool closed=false,changed=false;
        try{
            using(var src=Assembly.GetExecutingAssembly().GetManifestResourceStream("QuietClip.exe"))
            using(var dst=new FileStream(staged,FileMode.CreateNew,FileAccess.Write,FileShare.None)){
                src.CopyTo(dst);dst.Flush(true);
            }
            if(Hash(staged)!=Build.Hash)throw new Exception("Файл в установщике повреждён. Скачай архив ещё раз.");
            if(exists){
                Stop(target);closed=running;
                if(!Local(target)||Hash(target)!=old)throw new Exception("Файл изменился во время обновления. Попробуй снова.");
                File.Replace(staged,target,backup);
            }else File.Move(staged,target);
            changed=true;
            if(Hash(target)!=Build.Hash)throw new Exception("Ошибка проверки установленного файла.");
            if(exists && HasKey() && !File.Exists(Marker(target)) && (old==Personal||old.StartsWith("5D873DCFACB4310F")))
                File.WriteAllText(Marker(target),"done");
            if(!Launch(target,exists,resume))throw new Exception("Новая версия не смогла запуститься.");
            Register(target);
        } catch(Exception problem){
            if(changed&&exists&&Window()==IntPtr.Zero&&File.Exists(backup)&&Hash(backup)==old&&Hash(target)==Build.Hash){
                File.Replace(backup,target,null);
                if(closed)Launch(target,false,false);
                throw new Exception("Вернул прежнюю версию. "+problem.Message);
            }
            if(!changed&&closed&&File.Exists(target)&&Hash(target)==old&&Window()==IntPtr.Zero)Launch(target,false,false);
            throw;
        }finally{
            if(File.Exists(staged))File.Delete(staged);
        }
    }
}
