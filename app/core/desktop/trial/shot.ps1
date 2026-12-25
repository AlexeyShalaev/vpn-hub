# Clicks in the window of the app ("x,y" from its top left corner, "wheel:n") and saves its picture. The name "none" is for clicks alone.
param([string]$Name, [Parameter(ValueFromRemainingArguments)][string[]]$Steps)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
Add-Type @'
using System; using System.Runtime.InteropServices;
public static class W {
  public struct Rect { public int Left, Top, Right, Bottom; }
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern IntPtr FindWindow(string c, string t);
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr w, out Rect r);
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr w);
  [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
  [DllImport("user32.dll")] public static extern void keybd_event(byte key, byte scan, uint f, UIntPtr e);
  [DllImport("user32.dll")] public static extern bool SetCursorPos(int x, int y);
  [DllImport("user32.dll")] public static extern void mouse_event(uint f, uint x, uint y, int d, UIntPtr e);
}
'@
$window = [W]::FindWindow('FLUTTER_RUNNER_WIN32_WINDOW', 'VPN Hub')
if ($window -eq [IntPtr]::Zero) { throw 'no window' }
[void][W]::SetForegroundWindow($window)
Start-Sleep -Milliseconds 200
if ([W]::GetForegroundWindow() -ne $window) { # a panel of Windows is open over it, such as the notifications
  [W]::keybd_event(0x1B, 0, 0, [UIntPtr]::Zero)
  [W]::keybd_event(0x1B, 0, 2, [UIntPtr]::Zero)
  Start-Sleep -Milliseconds 1000
  [void][W]::SetForegroundWindow($window)
  Start-Sleep -Milliseconds 1000 # the first click after it was lost otherwise
}
$r = New-Object W+Rect
[void][W]::GetWindowRect($window, [ref]$r)
function Click([int]$x, [int]$y) {
  [void][W]::SetCursorPos($r.Left + $x, $r.Top + $y)
  Start-Sleep -Milliseconds 200
  [W]::mouse_event(2, 0, 0, 0, [UIntPtr]::Zero)
  Start-Sleep -Milliseconds 60
  [W]::mouse_event(4, 0, 0, 0, [UIntPtr]::Zero)
}
for ($i = 0; $i -lt 3 -and [W]::GetForegroundWindow() -ne $window; $i++) { # a closed message of Windows takes one more click
  Click 160 14 # the title
  Start-Sleep -Milliseconds 700
}
foreach ($step in $Steps) {
  if ($step -like 'wheel:*') {
    [void][W]::SetCursorPos($r.Left + 178, $r.Top + 400)
    Start-Sleep -Milliseconds 300
    [W]::mouse_event(0x800, 0, 0, [int]$step.Substring(6), [UIntPtr]::Zero)
  } else {
    $x, $y = $step.Split(',')
    Click $x $y
  }
  Start-Sleep -Milliseconds 1500
}
if ($Name -eq 'none') { exit }
Start-Sleep -Milliseconds 1500
$picture = New-Object Drawing.Bitmap ($r.Right - $r.Left), ($r.Bottom - $r.Top)
[Drawing.Graphics]::FromImage($picture).CopyFromScreen($r.Left, $r.Top, 0, 0, $picture.Size)
New-Item -ItemType Directory -Force $env:SHOTS | Out-Null
$picture.Save("$env:SHOTS\$Name.png")
