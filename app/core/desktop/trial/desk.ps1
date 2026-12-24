# Gives the trial a large screen with nothing in front. A fresh Windows 11 covers it with its questions about privacy.
$policy = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\OOBE'
New-Item $policy -Force | Out-Null
Set-ItemProperty $policy DisablePrivacyExperience 1 -Type DWord
foreach ($name in 'WWAHost', 'CloudExperienceHost', 'UserOOBEBroker') {
  Stop-Process -Name $name -Force -ErrorAction SilentlyContinue
}
Add-Type @'
using System; using System.Runtime.InteropServices;
public static class Screen {
  [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)] public struct Mode {
    [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 32)] public string Name;
    public short Spec, Driver, Size, Extra; public int Fields, X, Y, Turn, Fixed;
    public short Color, Duplex, YResolution, TrueType, Collate;
    [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 32)] public string Form;
    public short Pixels; public int Bits, Width, Height, Flags, Frequency, A, B, C, D, E, F, G, H;
  }
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern bool EnumDisplaySettings(string device, int number, ref Mode mode);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern int ChangeDisplaySettings(ref Mode mode, int flags);
}
'@
$mode = New-Object Screen+Mode
$mode.Size = [Runtime.InteropServices.Marshal]::SizeOf([type]'Screen+Mode')
$usual = [NullString]::Value # the first screen; a plain $null would arrive as an empty name
$best, $width, $sizes = -1, 0, @()
for ($n = 0; [Screen]::EnumDisplaySettings($usual, $n, [ref]$mode); $n++) {
  $sizes += "$($mode.Width)x$($mode.Height)"
  if ($mode.Height -ge 1000 -and $mode.Height -le 1200 -and $mode.Width -gt $width) { $best, $width = $n, $mode.Width }
}
if ($best -lt 0) { "no large screen among: $($sizes | Select-Object -Unique)" } else {
  [void][Screen]::EnumDisplaySettings($usual, $best, [ref]$mode)
  "$($mode.Width) x $($mode.Height): $([Screen]::ChangeDisplaySettings([ref]$mode, 0))"
}
Start-Sleep 5
Stop-Process -Name StartMenuExperienceHost, SearchHost -Force -ErrorAction SilentlyContinue # its menu opens by itself then
Start-Sleep 3
