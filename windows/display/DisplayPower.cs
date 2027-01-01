// SPDX-License-Identifier: Apache-2.0
// Read-only Windows session notifications. PAIR owns the stdin pipe.
using System;
using System.IO;
using System.Runtime.InteropServices;

internal static class DisplayPower
{
    static readonly Guid SessionDisplay = new Guid("2B84C20E-AD23-4DDF-93DB-05FFBD7EFCA5");
    const int DeviceNotifyCallback = 2;
    const int PowerSettingChange = 0x8013;
    [UnmanagedFunctionPointer(CallingConvention.Winapi)]
    delegate uint Notify(IntPtr context, uint kind, IntPtr data);
    static readonly Notify Handler = OnChange;

    [StructLayout(LayoutKind.Sequential)]
    struct Subscription { public IntPtr Callback, Context; }

    [DllImport("powrprof.dll")]
    static extern uint PowerSettingRegisterNotification(ref Guid setting, int flags,
        ref Subscription recipient, out IntPtr registration);
    [DllImport("powrprof.dll")]
    static extern uint PowerSettingUnregisterNotification(IntPtr registration);

    static uint OnChange(IntPtr context, uint kind, IntPtr data)
    {
        // POWERBROADCAST_SETTING = GUID, DWORD length, then a DWORD display state.
        if (kind != PowerSettingChange || data == IntPtr.Zero ||
            !SessionDisplay.Equals(Marshal.PtrToStructure(data, typeof(Guid))) ||
            Marshal.ReadInt32(data, 16) != 4) return 0;
        int value = Marshal.ReadInt32(data, 20);
        try {
            Console.WriteLine(value == 0 ? "off" : value == 1 || value == 2 ? "on" : "unknown");
        } catch (IOException) { /* PAIR closed the pipe. */ }
        return 0;
    }

    static int Main()
    {
        var sub = new Subscription { Callback = Marshal.GetFunctionPointerForDelegate(Handler) };
        Guid id = SessionDisplay;
        IntPtr handle;
        if (PowerSettingRegisterNotification(ref id, DeviceNotifyCallback, ref sub, out handle) != 0)
            return 1;
        try { Console.ReadLine(); }
        finally { PowerSettingUnregisterNotification(handle); }
        return 0;
    }
}
