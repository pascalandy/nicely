// Prints what every command must know about a document before it runs.
var d = Document.openDocument(scriptArgs[0]);
var r = { locked: d.needsPassword(), pdf: d.isPDF(), pages: 0, encrypted: false, repaired: false };
if (!r.locked) r.pages = d.countPages();
if (r.pdf) {
	r.repaired = d.wasRepaired();
	r.encrypted = d.getMetaData("encryption") != "None";
}
print(JSON.stringify(r));
