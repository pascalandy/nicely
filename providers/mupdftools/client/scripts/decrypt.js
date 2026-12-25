// Arguments: input, output, password file.
var d = Document.openDocument(scriptArgs[0]);
var word = readFile(scriptArgs[2]).asString().replace(/\r?\n$/, "");
if (!d.authenticatePassword(word)) {
	print(JSON.stringify({ wrong_password: true }));
} else {
	d.save(scriptArgs[1], "encrypt=none");
	var out = Document.openDocument(scriptArgs[1]);
	if (out.needsPassword()) throw new Error("NCLY the output still needs a password");
	print(JSON.stringify({ pages: out.countPages() }));
}
