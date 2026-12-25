// Arguments: input, output, certificate, certificate password file.
var d = Document.openDocument(scriptArgs[0]);
var word = readFile(scriptArgs[3]).asString().replace(/\r?\n$/, "");
var signed = 0, i, k;
for (i = 0; i < d.countPages(); i++) {
	var widgets = d.loadPage(i).getWidgets();
	for (k = 0; k < widgets.length; k++) {
		if (widgets[k].getFieldType() == "signature" && !widgets[k].isSigned()) {
			widgets[k].sign(new PDFPKCS7Signer(scriptArgs[2], word));
			signed++;
		}
	}
}
if (signed) d.save(scriptArgs[1], "incremental");
print(JSON.stringify({ signed: signed, pages: d.countPages() }));
