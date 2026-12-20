"""Adds PixelBeam with its cover to the Ports game list, keeping the other entries."""
import os
import shutil
import xml.etree.ElementTree as ET

home = os.path.expanduser("~")
# EmulationStation prefers a list in the ROM folder over its own.
path = os.path.join(home, "RetroPie/roms/ports/gamelist.xml")
if not os.path.exists(path):
    path = os.path.join(home, ".emulationstation/gamelists/ports/gamelist.xml")

if os.path.exists(path):
    tree = ET.parse(path)
    shutil.copy(path, path + ".bak")
else:
    os.makedirs(os.path.dirname(path), exist_ok=True)
    tree = ET.ElementTree(ET.Element("gameList"))

root = tree.getroot()
# The program used to be called RetroGameShare.
for old in [g for g in root.findall("game") if (g.findtext("path") or "").endswith("/RetroGameShare.sh")]:
    root.remove(old)
game = next((g for g in root.findall("game") if (g.findtext("path") or "").endswith("PixelBeam.sh")), None)
if game is None:
    game = ET.SubElement(root, "game")
for tag, value in (
    ("path", "./PixelBeam.sh"),
    ("name", "PixelBeam"),
    ("desc", "Copy games between handhelds over Wi-Fi."),
    ("image", os.path.join(home, ".emulationstation/downloaded_images/ports/PixelBeam.png")),
):
    element = game.find(tag)
    if element is None:
        element = ET.SubElement(game, tag)
    element.text = value
tree.write(path, encoding="utf-8", xml_declaration=True)
