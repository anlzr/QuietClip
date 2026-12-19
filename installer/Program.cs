using System;
using System.IO;
using System.Drawing;
using System.Threading;
using System.Windows.Forms;

sealed class Setup:Form{
    string target;
    Label headline,body,place,detail;
    Button choose,next;
    Label TextAt(int y,int height,float size,bool bold,Color color){
        Label item=new Label{AutoSize=false,Bounds=new Rectangle(28,y,510,height),
            Font=new Font("Segoe UI",size,bold?FontStyle.Bold:FontStyle.Regular),ForeColor=color};
        Controls.Add(item);return item;
    }
    public Setup(){
        Text="QuietClip 1.1";
        Font=new Font("Segoe UI",10);
        AutoScaleMode=AutoScaleMode.Dpi;
        ClientSize=new Size(566,361);
        BackColor=Color.White;
        FormBorderStyle=FormBorderStyle.FixedDialog;
        MaximizeBox=false;
        StartPosition=FormStartPosition.CenterScreen;
        Color ink=Color.FromArgb(21,44,71);
        Color blue=Color.FromArgb(21,89,200);
        Color muted=Color.FromArgb(66,89,118);
        TextAt(21,25,10,true,blue).Text="QuietClip    /    1.1";
        headline=TextAt(55,43,17,true,ink);
        body=TextAt(108,73,10,false,ink);
        place=TextAt(186,47,9,false,muted);
        place.AutoEllipsis=true;
        detail=TextAt(239,49,9,false,muted);
        choose=new Button{Bounds=new Rectangle(28,296,210,41),Text="Выбрать старую копию",FlatStyle=FlatStyle.Flat,ForeColor=blue,BackColor=Color.White};
        next=new Button{Bounds=new Rectangle(267,296,270,41),Text="Установить и запустить",FlatStyle=FlatStyle.Flat,ForeColor=Color.White,BackColor=blue};
        next.FlatAppearance.BorderSize=0;
        Controls.Add(choose); Controls.Add(next);AcceptButton=next;
        next.Click+=DoInstall;
        choose.Click+=SelectOld;
        UpdateTarget(Install.Find());
    }
    void UpdateTarget(string name){
        target=name;
        bool exists=File.Exists(target);
        bool valid=exists&&Install.Valid(target);
        bool current=valid&&Install.Hash(target)==Build.Hash;
        bool restore=Install.NeedsRecovery(target);
        if(exists&&!valid){
            headline.Text="В этой папке другой файл";
            body.Text="Содержимое останется без изменений. Выбери QuietClip.exe из предыдущей сборки.";
            next.Enabled=false;
        }else{
            next.Enabled=true;
            headline.Text=current?"QuietClip 1.1 уже установлен":valid?"Обновить QuietClip до версии 1.1?":restore?"Нашлись настройки iPhone":"Установить QuietClip 1.1?";
            body.Text=current?"Можно открыть программу и продолжить пользоваться буфером.":restore?
                "Адрес для iPhone сохранён. Для новой папки Windows может попросить ещё раз разрешить связь по сети.":valid?
                "Установщик закроет предыдущую версию, сохранит её копию и откроет новую. Настройки и команда на iPhone сохранятся.":
                "После установки откроется инструкция на русском. Она поможет подключить iPhone и настроить двойное касание.";
            next.Text=current?"Открыть QuietClip":valid?"Обновить и запустить":restore?"Восстановить и запустить":"Установить и запустить";
        }
        place.Text="Папка программы\r\n"+Path.GetDirectoryName(name);
        detail.Text=valid?"Остальные файлы в папке останутся на месте.": "Если раньше уже пользовался QuietClip, можно указать прежний файл QuietClip.exe кнопкой слева.";
    }
    void SelectOld(object sender,EventArgs e){
        using(var picker=new OpenFileDialog{Title="Где находится прежняя версия QuietClip?",Filter="Программа QuietClip|*.exe",CheckFileExists=true,RestoreDirectory=true}){
            if(picker.ShowDialog(this)!=DialogResult.OK)return;
            if(!Install.Valid(picker.FileName)){
                MessageBox.Show(this,"Этот файл не совпадает с проверенной сборкой QuietClip. Я оставил его без изменений.","QuietClip",MessageBoxButtons.OK,MessageBoxIcon.Information);
                return;
            }
            UpdateTarget(picker.FileName);
        }
    }
    void DoInstall(object sender,EventArgs e){
        next.Enabled=false;choose.Enabled=false;UseWaitCursor=true;
        next.Text="Запускаю QuietClip…"; Refresh();
        try {Install.Apply(target);Close();}
        catch(Exception ex){
            MessageBox.Show(this,ex.Message,"Не удалось обновить QuietClip",MessageBoxButtons.OK,MessageBoxIcon.Warning);
            UseWaitCursor=false;choose.Enabled=true;UpdateTarget(target);
        }
    }
    [STAThread] static void Main(){
        Application.EnableVisualStyles();
        Application.SetCompatibleTextRenderingDefault(false);
        try{
            bool first;
            using(var mutex=new Mutex(true,@"Local\QuietClip-Setup-1",out first)){
                if(!first){MessageBox.Show("Установщик QuietClip уже открыт.");return;}
                Application.Run(new Setup());
            }
        }catch(Exception e){MessageBox.Show(e.Message,"QuietClip 1.1",MessageBoxButtons.OK,MessageBoxIcon.Warning);}
    }
}
