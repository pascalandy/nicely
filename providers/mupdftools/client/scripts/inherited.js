// Prints the boxes and the rotation that pages inherit from the page tree, which mutool pages leaves out.
var d = Document.openDocument(scriptArgs[0]), list = [];
for (var i = 0; i < d.countPages(); i++) {
	["MediaBox", "CropBox", "Rotate"].forEach(function (name) {
		var o = d.findPage(i).resolve(), own = true;
		for (var depth = 0; depth < 100 && o && !o.isNull(); depth++) {
			var v = o.get(name);
			if (v && !v.isNull()) {
				if (own) return;
				v = v.resolve();
				var values = [];
				if (name == "Rotate") values.push(v.asNumber());
				else for (var k = 0; k < 4; k++) values.push(v.get(k).asNumber());
				list.push({ page: i + 1, name: name, values: values });
				return;
			}
			own = false;
			o = o.get("Parent");
			if (o) o = o.resolve();
		}
	});
}
print(JSON.stringify(list));
