// Arguments: input, output, method, user password file, owner password file.
// The passwords stay in their files, because mutool clean would show them in the process list.
function secret(path) { return readFile(path).asString().replace(/\r?\n$/, ""); }
var user = secret(scriptArgs[3]), owner = secret(scriptArgs[4]);
var d = Document.openDocument(scriptArgs[0]);
d.save(scriptArgs[1], "encrypt=" + scriptArgs[2] + ",user-password=" + user + ",owner-password=" + owner);
var out = Document.openDocument(scriptArgs[1]);
if (!out.needsPassword() || !out.authenticatePassword(user)) throw new Error("NCLY the new password does not open the output");
print(JSON.stringify({ pages: out.countPages(), encryption: out.getMetaData("encryption") }));
