"""The place for icons in the panel of a desktop, which the machines of GitHub do not have.

panel.py                 waits for icons (org.kde.StatusNotifierWatcher)
panel.py click A|B       clicks the line of the menu that is called A or B
panel.py pick NAME LINE  shows the menu like the panels of desktops do, saves a picture and clicks with the mouse
panel.py hold            is another program that has Ctrl+Alt+V
panel.py language 1      switches the keyboard to its second language
"""

import ctypes
import os
import subprocess
import sys

from gi.repository import Gio, GLib

NAME, PATH = "org.kde.StatusNotifierWatcher", "/StatusNotifierWatcher"
ABOUT = """<node><interface name="org.kde.StatusNotifierWatcher">
<method name="RegisterStatusNotifierItem"><arg type="s" direction="in"/></method>
<method name="RegisterStatusNotifierHost"><arg type="s" direction="in"/></method>
<property name="RegisteredStatusNotifierItems" type="as" access="read"/>
<property name="IsStatusNotifierHostRegistered" type="b" access="read"/>
<property name="ProtocolVersion" type="i" access="read"/>
<signal name="StatusNotifierItemRegistered"><arg type="s"/></signal>
<signal name="StatusNotifierHostRegistered"/>
</interface></node>"""
bus = Gio.bus_get_sync(Gio.BusType.SESSION)
items: list[str] = []


def call(owner, path, interface, method, args=None):
    return bus.call_sync(owner, path, interface, method, args, None, 0, 5000).unpack()


def wait():
    def on_call(_bus, sender, _path, _interface, method, args, invocation):
        if method == "RegisterStatusNotifierItem":
            text = args.unpack()[0]
            items[:] = [sender + text if text.startswith("/") else text + "/StatusNotifierItem"]
            print("icon", items, flush=True)
        invocation.return_value(None)

    def on_get(_bus, _sender, _path, _interface, name):
        if name == "RegisteredStatusNotifierItems":
            return GLib.Variant("as", items)
        return GLib.Variant("i", 0) if name == "ProtocolVersion" else GLib.Variant("b", True)

    about = Gio.DBusNodeInfo.new_for_xml(ABOUT).interfaces[0]
    bus.register_object(PATH, about, on_call, on_get, None)
    Gio.bus_own_name_on_connection(bus, NAME, 0, None, None)
    GLib.MainLoop().run()


def icon():
    get = "org.freedesktop.DBus.Properties"
    [item] = call(NAME, PATH, get, "Get", GLib.Variant("(ss)", (NAME, "RegisteredStatusNotifierItems")))[0]
    owner, _, path = item.partition("/")
    about = call(owner, "/" + path, get, "GetAll", GLib.Variant("(s)", ("org.kde.StatusNotifierItem",)))[0]
    print({name: about.get(name) for name in ("IconName", "IconThemePath", "Title", "Status")})
    return owner, about


def click(titles):
    owner, about = icon()
    lines = call(owner, about["Menu"], "com.canonical.dbusmenu", "GetLayout", GLib.Variant("(iias)", (0, -1, [])))[1][2]
    print([line[1].get("label") for line in lines])
    [found] = [line[0] for line in lines if line[1].get("label") in titles]
    event = GLib.Variant("(isvu)", (found, "clicked", GLib.Variant("s", ""), 0))
    call(owner, about["Menu"], "com.canonical.dbusmenu", "Event", event)


def pick(name, title):
    import gi

    gi.require_version("Gtk", "3.0")
    gi.require_version("DbusmenuGtk3", "0.4")
    from gi.repository import DbusmenuGtk3, Gtk

    owner, about = icon()
    menu = DbusmenuGtk3.Menu.new(owner, about["Menu"])

    def look():
        place = None
        for item in menu.get_children():
            marked = isinstance(item, Gtk.CheckMenuItem) and item.get_active()
            print("[x]" if marked else "   ", item.get_label())
            if (item.get_label() or "").split(" · ")[0] == title:
                _, x, y = item.get_window().get_origin()
                size = item.get_allocation()
                place = x + size.x + size.width // 2, y + size.y + size.height // 2
        sys.stdout.flush()
        if place:
            subprocess.run(["xdotool", "mousemove", *map(str, place), "sleep", "0.4"], check=True)
        subprocess.Popen(
            f"import -window root '{os.environ['SHOTS']}/{name}.png'" + ("; xdotool click 1" if place else ""), shell=True
        )
        GLib.timeout_add(3000, Gtk.main_quit)

    GLib.timeout_add(700, lambda: menu.popup(None, None, lambda *_: (900, 40, True), None, 0, 0))
    GLib.timeout_add(1700, look)
    Gtk.main()


def display():
    x11 = ctypes.CDLL("libX11.so.6")
    x11.XOpenDisplay.restype = ctypes.c_void_p
    x11.XDefaultRootWindow.restype = ctypes.c_ulong
    return x11, ctypes.c_void_p(x11.XOpenDisplay(None))


def hold():
    x11, screen = display()
    key = x11.XKeysymToKeycode(screen, ctypes.c_ulong(ord("v")))
    x11.XGrabKey(screen, key, 4 | 8, ctypes.c_ulong(x11.XDefaultRootWindow(screen)), 0, 1, 1)
    x11.XSync(screen, 0)
    print("held", flush=True)
    while True:
        x11.XNextEvent(screen, ctypes.create_string_buffer(256))


def language(number):
    x11, screen = display()
    x11.XkbLockGroup(screen, 0x100, number)
    x11.XSync(screen, 0)


match sys.argv[1:]:
    case ["click", titles]:
        click(titles.split("|"))
    case ["pick", name, title]:
        pick(name, title)
    case ["hold"]:
        hold()
    case ["language", number]:
        language(int(number))
    case _:
        wait()
