// Arguments: input, object number, and the output of a run. Without an output, the script only names the kind.
var d = Document.openDocument(scriptArgs[0]);
var ref = d.newIndirect(parseInt(scriptArgs[1], 10)), o = ref.resolve(), kind = "";
function has(v) { return v && !v.isNull(); }
if (has(o) && o.isDictionary()) {
	if (String(o.get("Subtype")) == "/Image") {
		kind = "image";
		if (scriptArgs[2]) {
			var pix = d.loadImage(ref).toPixmap(), space = pix.getColorSpace();
			if (space && !space.isGray() && !space.isRGB()) pix = pix.convertToColorSpace(ColorSpace.DeviceRGB);
			pix.saveAsPNG(scriptArgs[2]);
		}
	} else {
		if (has(o.get("DescendantFonts"))) o = o.get("DescendantFonts").get(0).resolve();
		var info = has(o.get("FontDescriptor")) ? o.get("FontDescriptor") : o;
		var names = { FontFile: "type1", FontFile2: "truetype", FontFile3: "cff" };
		for (var name in names) {
			if (!has(info.get(name))) continue;
			kind = names[name];
			if (scriptArgs[2]) info.get(name).readStream().save(scriptArgs[2]);
		}
	}
}
print(JSON.stringify({ kind: kind }));
