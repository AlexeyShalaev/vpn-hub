# Gives the trial a large screen with nothing in front. A fresh Windows 11 covers it with its questions about privacy.
$policy = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\OOBE'
New-Item $policy -Force | Out-Null
Set-ItemProperty $policy DisablePrivacyExperience 1 -Type DWord
Get-Process WWAHost, CloudExperienceHost*, UserOOBEBroker -ErrorAction SilentlyContinue | ForEach-Object { "closing $($_.Name)"; $_ } | Stop-Process -Force -ErrorAction Continue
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
$best = $null
for ($n = 0; [Screen]::EnumDisplaySettings($null, $n, [ref]$mode); $n++) {
  if ($mode.Height -ge 1000 -and $mode.Height -le 1200 -and ($null -eq $best -or $mode.Width -gt $best.Width)) { $best = $mode }
}
if ($null -eq $best) { "no large screen among $n" } else { "$($best.Width) x $($best.Height): $([Screen]::ChangeDisplaySettings([ref]$best, 0))" }
Start-Sleep 2
