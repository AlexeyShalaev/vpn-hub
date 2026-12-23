"""The place for icons in the panel of a desktop, which the machines of GitHub do not have.

panel.py            waits for icons (org.kde.StatusNotifierWatcher)
panel.py click A|B  clicks the line of the menu that is called A or B
"""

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


def click(titles):
    get = "org.freedesktop.DBus.Properties"
    [item] = call(NAME, PATH, get, "Get", GLib.Variant("(ss)", (NAME, "RegisteredStatusNotifierItems")))[0]
    owner, _, path = item.partition("/")
    about = call(owner, "/" + path, get, "GetAll", GLib.Variant("(s)", ("org.kde.StatusNotifierItem",)))[0]
    print({name: about.get(name) for name in ("IconName", "IconThemePath", "Title", "Status")})
    lines = call(owner, about["Menu"], "com.canonical.dbusmenu", "GetLayout", GLib.Variant("(iias)", (0, -1, [])))[1][2]
    print([line[1].get("label") for line in lines])
    [found] = [line[0] for line in lines if line[1].get("label") in titles]
    event = GLib.Variant("(isvu)", (found, "clicked", GLib.Variant("s", ""), 0))
    call(owner, about["Menu"], "com.canonical.dbusmenu", "Event", event)


click(sys.argv[2].split("|")) if len(sys.argv) > 1 else wait()
