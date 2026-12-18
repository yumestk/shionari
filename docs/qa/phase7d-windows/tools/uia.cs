using System;
using System.IO;
using System.Threading;
using System.Windows.Automation;
class Entry {
 [STAThread] static int Main(string[] a) {
  var root=AutomationElement.FromHandle(new IntPtr(long.Parse(a[0])));
  for(int i=0;i<60;i++) {
   try {
    using(var w=new StreamWriter(a[1],false,System.Text.Encoding.UTF8)) {
     int j=0;
     var items=root.FindAll(TreeScope.Descendants,Condition.TrueCondition);
     foreach(AutomationElement it in items){
      string n=it.Current.Name;
      var t=it.Current.ControlType;
      if(n.Length>0) w.WriteLine(t.ProgrammaticName+" "+n);
      if(a.Length>2 && t==ControlType.RadioButton && it.Current.IsEnabled && "radio-"+n.Trim()==a[2]){
       ((SelectionItemPattern)it.GetCurrentPattern(SelectionItemPattern.Pattern)).Select();
       return 0;
      }
      if(a.Length>2 && t==ControlType.Button && it.Current.IsEnabled && n.Trim()==a[2] && ++j==(a.Length>3?int.Parse(a[3]):1)){
       ((InvokePattern)it.GetCurrentPattern(InvokePattern.Pattern)).Invoke();
       return 0;
      }
     }
     if(a.Length==2 && items.Count>6)return 0;
    }
   }catch(Exception e){File.WriteAllText(a[1],e.Message);}
   Thread.Sleep(120);
  }
  return 2;
 }
}
