# Uses what is next to the clock like a person does.
#   menu.ps1 pick NAME LINE     opens the menu of the icon, saves a picture of the screen and clicks the line
#   menu.ps1 button NAME TEXT   saves a picture of the screen and clicks the button of a message
#   menu.ps1 center NAME TEXT   the same in the list of old messages
#   menu.ps1 press              Ctrl+Alt+Shift+V
#   menu.ps1 hold               is another program that has these keys
#   menu.ps1 screen NAME        saves a picture of the screen and tells which window is in front
#   menu.ps1 loud               lets messages appear: a fresh Windows 11 is told not to disturb
#   menu.ps1 quiet              stops that: other messages would lie over the window in the big trial
param([string]$What, [string]$Name, [string]$Text, [int]$Again = 0)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing, System.Windows.Forms, UIAutomationClient, UIAutomationTypes
Add-Type @'
using System; using System.Runtime.InteropServices; using System.Text;
public static class M {
  public struct Rect { public int Left, Top, Right, Bottom; }
  public struct Icon { public int Size; public IntPtr Window; public uint Id; public Guid Guid; }
  public struct Message { public IntPtr Window; public uint Id; public IntPtr W, L; public uint Time; public int X, Y; }
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern IntPtr FindWindow(string c, string t);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern IntPtr FindWindowEx(IntPtr p, IntPtr after, string c, string t);
  [DllImport("shell32.dll")] public static extern int Shell_NotifyIconGetRect(ref Icon icon, out Rect r);
  [DllImport("user32.dll")] public static extern bool SetCursorPos(int x, int y);
  [DllImport("user32.dll")] public static extern void mouse_event(uint f, uint x, uint y, int d, UIntPtr e);
  [DllImport("user32.dll")] public static extern void keybd_event(byte key, byte scan, uint flags, UIntPtr e);
  [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr w);
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr w, uint m, IntPtr a, IntPtr b);
  [DllImport("user32.dll")] public static extern IntPtr SendMessage(IntPtr w, uint m, IntPtr a, IntPtr b);
  [DllImport("user32.dll")] public static extern int GetMenuItemCount(IntPtr menu);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern int GetMenuString(IntPtr menu, uint item, StringBuilder text, int max, uint flags);
  [DllImport("user32.dll")] public static extern uint GetMenuState(IntPtr menu, uint item, uint flags);
  [DllImport("user32.dll")] public static extern bool GetMenuItemRect(IntPtr w, IntPtr menu, uint item, out Rect r);
  [DllImport("user32.dll")] public static extern bool RegisterHotKey(IntPtr w, int id, uint helpers, uint key);
  [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern int GetWindowText(IntPtr w, StringBuilder text, int max);
  [DllImport("user32.dll")] public static extern int GetMessage(out Message m, IntPtr w, uint a, uint b);
}
'@
function Screen([string]$Name) {
  $size = [Windows.Forms.Screen]::PrimaryScreen.Bounds
  $picture = New-Object Drawing.Bitmap $size.Width, $size.Height
  [Drawing.Graphics]::FromImage($picture).CopyFromScreen(0, 0, 0, 0, $picture.Size)
  New-Item -ItemType Directory -Force $env:SHOTS | Out-Null
  $picture.Save("$env:SHOTS\$Name.png")
}
function Click([int]$X, [int]$Y, [uint32]$Down = 2) {
  [void][M]::SetCursorPos($X, $Y)
  Start-Sleep -Milliseconds 300
  Press $Down
}
function Press([uint32]$Down = 2) {
  [M]::mouse_event($Down, 0, 0, 0, [UIntPtr]::Zero)
  [M]::mouse_event($Down * 2, 0, 0, 0, [UIntPtr]::Zero)
}
function Key([byte[]]$Keys) {
  foreach ($key in $Keys) { [M]::keybd_event($key, 0, 0, [UIntPtr]::Zero) }
  [array]::Reverse($Keys)
  foreach ($key in $Keys) { [M]::keybd_event($key, 0, 2, [UIntPtr]::Zero) }
}
# The open menu of the program. The arrow next to the clock has a menu too, which goes away with Esc.
function Menu {
  for ($i = 0; $i -lt 15; $i++) {
    $menu = [M]::FindWindow('#32768', $null)
    if ($menu -ne [IntPtr]::Zero -and [M]::IsWindowVisible($menu)) {
      $title = New-Object Text.StringBuilder 200
      [void][M]::GetMenuString([M]::SendMessage($menu, 0x1E1, [IntPtr]0, [IntPtr]0), 0, $title, 200, 0x400)
      if ("$title" -like 'VPN*' -or [int]"$title"[0] -eq 0x41F) { return $menu } # the letter of a pause
      Key 0x1B
    }
    Start-Sleep -Milliseconds 200
  }
  return [IntPtr]::Zero
}
# The windows of Windows itself: the usual search of windows does not show them.
function Own {
  foreach ($class in 'Windows.UI.Core.CoreWindow', 'XamlExplorerHostIslandWindow', 'ControlCenterWindow') {
    $window = [IntPtr]::Zero
    while (($window = [M]::FindWindowEx([IntPtr]::Zero, $window, $class, [NullString]::Value)) -ne [IntPtr]::Zero) {
      if ([M]::IsWindowVisible($window)) { try { [Windows.Automation.AutomationElement]::FromHandle($window) } catch {} } # it may be busy
    }
  }
}
function Buttons {
  $kind = New-Object Windows.Automation.PropertyCondition ([Windows.Automation.AutomationElement]::ControlTypeProperty), ([Windows.Automation.ControlType]::Button)
  foreach ($window in Own) { $window.FindAll('Descendants', $kind) }
}
function Button([string]$Name, [string]$Text) {
  for ($i = 0; $i -lt 40; $i++) {
    # the highest one: a message that Windows forgot to take away may lie over the lower end of the list, and it is dead
    $found = Buttons | Where-Object { $_.Current.Name -eq $Text -and !$_.Current.BoundingRectangle.IsEmpty } |
      Sort-Object { $_.Current.BoundingRectangle.Y } | Select-Object -First 1
    if ($found) {
      Start-Sleep -Milliseconds 700 # it is still sliding in
      Screen $Name
      $place = $found.Current.BoundingRectangle
      "$Text`: $place"
      Click ($place.X + $place.Width / 2) ($place.Y + $place.Height / 2)
      return
    }
    Start-Sleep -Milliseconds 300
  }
  Screen "failed-$Name"
  Own | ForEach-Object { "$($_.Current.ClassName) '$($_.Current.Name)'" }
  Buttons | Select-Object -First 25 | ForEach-Object { "$($_.Current.Name) / $($_.Current.AutomationId)" }
  throw "no button '$Text'"
}
switch ($What) {
  'screen' {
    Screen $Name
    $title = New-Object Text.StringBuilder 200
    [void][M]::GetWindowText([M]::GetForegroundWindow(), $title, 200)
    "in front: $title"
  }
  { $_ -in 'loud', 'quiet' } {
    if ([Environment]::OSVersion.Version.Build -lt 22000) { exit }
    $wanted = if ($What -eq 'loud') { 'Off' } else { 'On' }
    $state = 'no button'
    Key 0x5B, 0x4E # Win+N
    for ($i = 0; $i -lt 30 -and $state -ne $wanted; $i++) { # the list may be slow to come and deaf at first
      Start-Sleep -Milliseconds 500
      try {
        $switch = Buttons | Where-Object { $_.Current.AutomationId -eq 'DoNotDisturbButton' } | Select-Object -First 1
        if (!$switch) { continue }
        $switch = $switch.GetCurrentPattern([Windows.Automation.TogglePattern]::Pattern)
        if ($switch.Current.ToggleState -ne $wanted) { $switch.Toggle(); Start-Sleep 1 }
        $state = "$($switch.Current.ToggleState)"
      } catch { "$_" } # it may be busy
    }
    Screen "m-0-$What"
    if ($state -ne $wanted) { throw "do not disturb: $state" }
    Key 0x5B, 0x4E
    Start-Sleep 1
  }
  'press' { Key 0x11, 0x12, 0x10, 0x56 }
  'button' { Button $Name $Text }
  'center' {
    [void][M]::SetCursorPos(400, 400) # it stays while the mouse is over it
    Start-Sleep 12 # it goes from the screen, or a click would find it instead of the list
    for ($i = 0; $i -lt 40 -and (Buttons | Where-Object { $_.Current.Name -eq $Text }); $i++) { Start-Sleep 1 }
    Key 0x5B, 0x4E # Win+N, and Win+A before Windows 11
    if ([Environment]::OSVersion.Version.Build -lt 22000) { Key 0x5B, 0x41 }
    Start-Sleep 3
    $folded = Buttons | Where-Object { $_.Current.AutomationId -eq 'ExpandButton' } | Select-Object -First 1 |
      Where-Object { $_.Current.Name -like '*Expand*' } # the same button folds an open one
    if ($folded) {
      $place = $folded.Current.BoundingRectangle
      Click ($place.X + $place.Width / 2) ($place.Y + $place.Height / 2)
      Start-Sleep 1
    }
    Button $Name $Text
  }
  'hold' {
    if (![M]::RegisterHotKey([IntPtr]::Zero, 1, 7, 0x56)) { throw 'somebody has these keys already' }
    'held'
    $message = New-Object M+Message
    while ([M]::GetMessage([ref]$message, [IntPtr]::Zero, 0, 0)) { "pressed $($message.Id)" }
  }
  'pick' {
    $window = [M]::FindWindow('FLUTTER_RUNNER_WIN32_WINDOW', 'VPN Hub')
    if ($window -eq [IntPtr]::Zero) { throw 'no window' }
    $menu = [IntPtr]::Zero
    for ($try = 0; $try -lt 4 -and $menu -eq [IntPtr]::Zero; $try++) {
      $icon = New-Object M+Icon
      $icon.Size, $icon.Window, $icon.Id = [Runtime.InteropServices.Marshal]::SizeOf([type]'M+Icon'), $window, 1
      $r = New-Object M+Rect
      $code = [M]::Shell_NotifyIconGetRect([ref]$icon, [ref]$r)
      "the icon: $code, $($r.Left),$($r.Top) - $($r.Right),$($r.Bottom)"
      if ($code -lt 0) { break }
      # the icons of killed programs go away under the mouse
      for ($x = $r.Left; $x -lt $r.Left + 200; $x += 8) { [void][M]::SetCursorPos($x, ($r.Top + $r.Bottom) / 2); Start-Sleep -Milliseconds 20 }
      Start-Sleep -Milliseconds 500
      [void][M]::Shell_NotifyIconGetRect([ref]$icon, [ref]$r)
      # a new icon may be behind the arrow, which takes the usual click
      if ($try % 2 -eq 1) { Click (($r.Left + $r.Right) / 2) (($r.Top + $r.Bottom) / 2); Start-Sleep 1; [void][M]::Shell_NotifyIconGetRect([ref]$icon, [ref]$r); "behind the arrow: $($r.Left),$($r.Top)" }
      Click (($r.Left + $r.Right) / 2) (($r.Top + $r.Bottom) / 2) 8
      $menu = Menu
      Start-Sleep -Milliseconds 500
      if (![M]::IsWindowVisible($menu)) { $menu = [IntPtr]::Zero } # another program took the focus from it
    }
    if ($menu -eq [IntPtr]::Zero) {
      Screen "failed-$Name"
      'the icon cannot be clicked here, so the window gets what the taskbar would send'
      [void][M]::PostMessage($window, 0x8001, [IntPtr]0, [IntPtr]((1 -shl 16) + 0x7B))
      $menu = Menu
      if ($menu -eq [IntPtr]::Zero) { throw 'no menu' }
    }
    Start-Sleep -Milliseconds 500
    $lines = [M]::SendMessage($menu, 0x1E1, [IntPtr]0, [IntPtr]0)
    $place = $null
    for ($i = 0; $i -lt [M]::GetMenuItemCount($lines); $i++) {
      $title = New-Object Text.StringBuilder 200
      [void][M]::GetMenuString($lines, $i, $title, 200, 0x400)
      $state = [M]::GetMenuState($lines, $i, 0x400)
      "$(if ($state -band 8) { '[x]' } else { '   ' }) $title"
      if (($title.ToString() -split "`t")[0] -eq $Text) {
        $r = New-Object M+Rect
        [void][M]::GetMenuItemRect($menu, $lines, $i, [ref]$r)
        $place = $r
      }
    }
    if (!$place) { throw "no line '$Text'" }
    [void][M]::SetCursorPos(($place.Left + $place.Right) / 2, ($place.Top + $place.Bottom) / 2)
    Start-Sleep -Milliseconds 400
    Screen $Name
    if ([M]::IsWindowVisible($menu)) { Press; exit }
    # a window of the machine itself has taken the focus meanwhile: the ones of GitHub ask to update its Linux again and again
    if ($Again -ge 3) { throw 'other windows close the menu' }
    'another window has closed the menu, once more'
    & $PSCommandPath $What $Name $Text ($Again + 1)
  }
}
