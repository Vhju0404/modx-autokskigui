using Mod.Core;
using Mod.KyGui;
using ModKit;

namespace Mod;

public static class ModRegistry
{
    public static void RegisterSelfTests()
    {
        ModSelfTest.ExtraPluginTests = KyGuiSelfTest.Run;
    }

    public static void RegisterAll()
    {
        ModSelfTest.ExtraPluginTests = KyGuiSelfTest.Run;
        ModHost.Register(SessionGuard.Instance);
        ModHost.Register(MapRouter.Instance);
        ModHost.Register(KyGuiPlugin.Instance);
        ModHost.Register(DevPilot.Instance);
    }
}
