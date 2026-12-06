using System;
using System.Collections.Concurrent;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Net.Sockets;
using System.Text;
using System.Text.Json;
using System.Threading;

namespace Mod.KyGui;

public sealed class KyGuiBridgeCmd
{
    public string Cmd = "";
    public string RawDataJson = "";
}

public sealed class KyGuiBridge
{
    private const string BrandTitle = "MOD X";
    private const string BrandTeam = "H TEAM";
    private const string BrandSessionKey = "HX9#2026!HTEAM@MODX";

    private readonly string _accountId;
    private readonly string _username;
    private readonly int _port;
    private readonly int _pid;

    private readonly object _sendLock = new();
    private readonly Queue<string> _outbox = new();
    private readonly AutoResetEvent _sendSignal = new(false);
    private readonly ConcurrentQueue<KyGuiBridgeCmd> _inbox = new();

    private volatile bool _started;
    private volatile bool _stopping;
    private volatile bool _connected;
    private TcpClient _client;
    private StreamWriter _writer;

    public bool IsConnected => _connected;

    public KyGuiBridge(string accountId, string username, int port)
    {
        _accountId = accountId ?? "";
        _username = username ?? "";
        _port = port > 0 ? port : 20296;
        try { _pid = Process.GetCurrentProcess().Id; } catch { _pid = 0; }
    }

    public static string ComputeClientSig(string accountId)
    {
        return FnvHex64(BrandTitle + ":" + BrandTeam + ":" + BrandSessionKey + ":C:" + (accountId ?? "").Trim());
    }

    public static string FnvHex64(string s)
    {
        ulong h = 14695981039346656037UL;
        for (int i = 0; i < s.Length; i++)
        {
            h ^= (byte)s[i];
            h *= 1099511628211UL;
        }
        return h.ToString("x16");
    }

    public void Start()
    {
        if (_started || string.IsNullOrEmpty(_accountId)) return;
        _started = true;
        _stopping = false;
        new Thread(ConnectionLoop) { IsBackground = true, Name = "MX_KyGui_Conn" }.Start();
        new Thread(SendLoop) { IsBackground = true, Name = "MX_KyGui_Send" }.Start();
    }

    public void Stop()
    {
        _stopping = true;
        _started = false;
        lock (_sendLock)
        {
            _connected = false;
            _outbox.Clear();
            try { _writer?.Dispose(); } catch { }
            try { _client?.Close(); } catch { }
            _writer = null;
            _client = null;
        }
        try { _sendSignal.Set(); } catch { }
    }

    public bool TryDequeueCommand(out KyGuiBridgeCmd cmd) => _inbox.TryDequeue(out cmd!);

    public void SendTelemetry(object payload)
    {
        EnqueueRaw(BuildEnvelopeJson("telemetry", payload));
    }

    public void SendEvent(string kind, string message)
    {
        EnqueueRaw(BuildEventJson(kind, message, null));
    }

    public void SendSnipeBought(string message, SnipeMatchHit hit)
    {
        EnqueueRaw(BuildEventJson("snipe_bought", message, hit));
    }

    public void SendCaptcha(string requestId, string imageB64, string hint)
    {
        using var ms = new MemoryStream();
        using (var w = new Utf8JsonWriter(ms))
        {
            w.WriteStartObject();
            w.WriteString("type", "captcha");
            w.WriteString("account_id", _accountId);
            w.WriteString("username", _username);
            w.WritePropertyName("payload");
            w.WriteStartObject();
            w.WriteString("request_id", requestId ?? "");
            w.WriteString("image_b64", imageB64 ?? "");
            w.WriteString("hint", hint ?? "");
            w.WriteEndObject();
            w.WriteEndObject();
        }
        EnqueueRaw(Encoding.UTF8.GetString(ms.ToArray()));
    }

    private string BuildHelloJson()
    {
        using var ms = new MemoryStream();
        using (var w = new Utf8JsonWriter(ms))
        {
            w.WriteStartObject();
            w.WriteString("type", "hello");
            w.WriteString("account_id", _accountId);
            w.WriteString("username", _username);
            w.WriteNumber("pid", _pid);
            w.WriteString("sig", ComputeClientSig(_accountId));
            w.WriteEndObject();
        }
        return Encoding.UTF8.GetString(ms.ToArray());
    }

    private string BuildEventJson(string kind, string message, SnipeMatchHit? snipe)
    {
        using var ms = new MemoryStream();
        using (var w = new Utf8JsonWriter(ms))
        {
            w.WriteStartObject();
            w.WriteString("type", "event");
            w.WriteString("account_id", _accountId);
            w.WriteString("username", _username);
            w.WritePropertyName("payload");
            w.WriteStartObject();
            w.WriteString("kind", kind ?? "");
            w.WriteString("message", message ?? "");
            if (snipe.HasValue)
            {
                var h = snipe.Value;
                w.WritePropertyName("snipe");
                w.WriteStartObject();
                w.WriteString("rule_name", h.Rule?.Name ?? "");
                w.WriteNumber("template_id", h.TemplateId);
                w.WriteString("item_name", h.ItemName ?? "");
                w.WriteNumber("item_id", h.ItemId);
                w.WriteNumber("quantity", h.Quantity);
                w.WriteString("currency", h.Currency ?? "gold");
                w.WriteNumber("total_price", h.TotalPrice);
                w.WriteNumber("unit_price", h.UnitPrice);
                w.WriteString("options", h.OptionsText ?? "");
                w.WriteEndObject();
            }
            w.WriteEndObject();
            w.WriteEndObject();
        }
        return Encoding.UTF8.GetString(ms.ToArray());
    }

    private string BuildEnvelopeJson(string type, object payload)
    {
        using var ms = new MemoryStream();
        using (var w = new Utf8JsonWriter(ms))
        {
            w.WriteStartObject();
            w.WriteString("type", type);
            w.WriteString("account_id", _accountId);
            w.WriteString("username", _username);
            w.WritePropertyName("payload");
            if (payload is KyGuiTelemetry t)
            {
                w.WriteStartObject();
                w.WriteNumber("char_id", t.CharId);
                w.WriteString("char_name", t.CharName);
                w.WriteNumber("gender", t.Gender);
                w.WriteNumber("map_id", t.MapId);
                w.WriteString("map_name", t.MapName);
                w.WriteNumber("zone_id", t.ZoneId);
                w.WriteNumber("zone_players", t.ZonePlayers);
                w.WriteNumber("zone_max", t.ZoneMax);
                w.WriteNumber("cx", t.CX);
                w.WriteNumber("cy", t.CY);
                w.WriteNumber("hp", t.HP);
                w.WriteNumber("hp_max", t.HPMax);
                w.WriteNumber("mp", t.MP);
                w.WriteNumber("mp_max", t.MPMax);
                w.WriteNumber("power", t.Power);
                w.WriteNumber("gold", t.Gold);
                w.WriteNumber("gem", t.Gem);
                w.WriteNumber("gem_lock", t.GemLock);
                w.WriteNumber("bag_used", t.BagUsed);
                w.WriteNumber("bag_max", t.BagMax);
                w.WriteNumber("box_used", t.BoxUsed);
                w.WriteNumber("box_max", t.BoxMax);
                w.WriteString("fsm_state", t.FsmState);
                w.WriteString("status_text", t.StatusText);
                w.WriteBoolean("paused", t.Paused);
                w.WriteBoolean("black_screen", t.BlackScreen);
                w.WriteString("active_proxy", t.ActiveProxy);
                w.WriteNumber("snipe_scan_count", t.SnipeScanCount);
                w.WriteNumber("snipe_bought_count", t.SnipeBoughtCount);
                w.WriteNumber("snipe_spent_gold", t.SnipeSpentGold);
                w.WriteNumber("snipe_spent_gem", t.SnipeSpentGem);
                w.WriteString("snipe_last_item", t.SnipeLastItem);
                w.WriteNumber("snipe_last_scan_ms", t.SnipeLastScanMs);
                w.WriteString("snipe_assigned_tabs", t.SnipeAssignedTabs);
                w.WriteNumber("snipe_stagger_ms", t.SnipeStaggerMs);
                w.WriteNumber("snipe_cooldown_sec", t.SnipeCooldownSec);
                w.WriteEndObject();
            }
            else
            {
                w.WriteStartObject();
                w.WriteEndObject();
            }
            w.WriteEndObject();
        }
        return Encoding.UTF8.GetString(ms.ToArray());
    }

    private void EnqueueRaw(string line)
    {
        if (!_connected || string.IsNullOrEmpty(line)) return;
        lock (_sendLock)
        {
            if (_outbox.Count >= 64) _outbox.Dequeue();
            _outbox.Enqueue(line);
        }
        try { _sendSignal.Set(); } catch { }
    }

    private void ConnectionLoop()
    {
        while (!_stopping)
        {
            TcpClient cli = null;
            StreamReader reader = null;
            StreamWriter writer = null;
            try
            {
                cli = new TcpClient { NoDelay = true };
                cli.Connect("127.0.0.1", _port);
                var stream = cli.GetStream();
                reader = new StreamReader(stream, Encoding.UTF8);
                writer = new StreamWriter(stream, new UTF8Encoding(false)) { AutoFlush = true };

                string hello = BuildHelloJson();
                lock (_sendLock)
                {
                    _client = cli;
                    _writer = writer;
                    _outbox.Clear();
                    _outbox.Enqueue(hello);
                    _connected = true;
                }
                _sendSignal.Set();

                string line;
                while (!_stopping && (line = reader.ReadLine()) != null)
                {
                    if (string.IsNullOrWhiteSpace(line)) continue;
                    ParseInboundLine(line);
                }
            }
            catch
            {
            }
            finally
            {
                lock (_sendLock)
                {
                    _connected = false;
                    try { _writer?.Dispose(); } catch { }
                    try { _client?.Close(); } catch { }
                    _writer = null;
                    _client = null;
                }
                try { writer?.Dispose(); } catch { }
                try { reader?.Dispose(); } catch { }
                try { cli?.Close(); } catch { }
            }
            if (!_stopping) Thread.Sleep(2500);
        }
    }

    private void SendLoop()
    {
        while (!_stopping)
        {
            _sendSignal.WaitOne(500);
            if (_stopping) break;
            while (true)
            {
                string line = null;
                StreamWriter writer = null;
                lock (_sendLock)
                {
                    if (!_connected || _writer == null || _outbox.Count == 0) break;
                    line = _outbox.Dequeue();
                    writer = _writer;
                }
                if (line == null || writer == null) break;
                try
                {
                    writer.WriteLine(line);
                }
                catch
                {
                    lock (_sendLock)
                    {
                        _connected = false;
                        try { _client?.Close(); } catch { }
                    }
                    break;
                }
            }
        }
    }

    private void ParseInboundLine(string line)
    {
        try
        {
            using var doc = JsonDocument.Parse(line);
            var root = doc.RootElement;
            if (root.ValueKind != JsonValueKind.Object) return;
            if (!root.TryGetProperty("cmd", out var cmdEl)) return;
            string cmd = cmdEl.GetString() ?? "";
            if (string.IsNullOrEmpty(cmd)) return;
            string rawData = root.TryGetProperty("data", out var dataEl) ? dataEl.GetRawText() : "";
            _inbox.Enqueue(new KyGuiBridgeCmd { Cmd = cmd, RawDataJson = rawData });
        }
        catch { }
    }
}

public struct KyGuiTelemetry
{
    public int CharId;
    public string CharName;
    public int Gender;
    public int MapId;
    public string MapName;
    public int ZoneId;
    public int ZonePlayers;
    public int ZoneMax;
    public int CX;
    public int CY;
    public long HP;
    public long HPMax;
    public long MP;
    public long MPMax;
    public long Power;
    public long Gold;
    public int Gem;
    public int GemLock;
    public int BagUsed;
    public int BagMax;
    public int BoxUsed;
    public int BoxMax;
    public string FsmState;
    public string StatusText;
    public bool Paused;
    public bool BlackScreen;
    public string ActiveProxy;
    public long SnipeScanCount;
    public int SnipeBoughtCount;
    public long SnipeSpentGold;
    public int SnipeSpentGem;
    public string SnipeLastItem;
    public long SnipeLastScanMs;
    public string SnipeAssignedTabs;
    public int SnipeStaggerMs;
    public int SnipeCooldownSec;
}
