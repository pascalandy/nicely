package client

// Encrypt holds the options of --encrypt. The passwords come from files,
// through the argument file of Exec. A restriction is y, n, or a level, and
// empty leaves its default.
type Encrypt struct {
	Bits                                string
	UserPasswordFile, OwnerPasswordFile string
	Print, Modify, Extract, Annotate    string
	Assemble, Form, ModifyOther         string
	Accessibility, UseAES               string
	CleartextMetadata, ForceV4, ForceR5 bool
	AllowInsecure, AllowWeak            bool
	StaticID, StaticAESIV               bool
}

// EncryptJob writes in to out with --encrypt. The passwords come before
// --bits, and the restrictions after it, as the topic encryption of qpdf
// and the experiments of a password after --bits say.
func EncryptJob(in Input, out string, o Encrypt) Job {
	a := when(nil, "--allow-weak-crypto", o.AllowWeak)
	a = when(a, "--static-id", o.StaticID)
	a = when(a, "--static-aes-iv", o.StaticAESIV)
	a = append(a, "--encrypt")
	if o.UserPasswordFile != "" {
		a = append(a, secret("--user-password=", o.UserPasswordFile))
	}
	if o.OwnerPasswordFile != "" {
		a = append(a, secret("--owner-password=", o.OwnerPasswordFile))
	}
	a = append(a, "--bits="+o.Bits)
	a = value(a, "--print", o.Print)
	a = value(a, "--modify", o.Modify)
	a = value(a, "--extract", o.Extract)
	a = value(a, "--annotate", o.Annotate)
	a = value(a, "--assemble", o.Assemble)
	a = value(a, "--form", o.Form)
	a = value(a, "--modify-other", o.ModifyOther)
	a = value(a, "--accessibility", o.Accessibility)
	a = value(a, "--use-aes", o.UseAES)
	a = when(a, "--cleartext-metadata", o.CleartextMetadata)
	a = when(a, "--force-V4", o.ForceV4)
	a = when(a, "--force-R5", o.ForceR5)
	a = when(a, "--allow-insecure", o.AllowInsecure)
	return job(in, append(append(a, "--"), out)...)
}

// DecryptJob writes in to out with --decrypt. With hexKey, the password file
// holds the encryption key in hex, as --password-is-hex-key reads it.
func DecryptJob(in Input, out string, hexKey bool) Job {
	a := when([]string{"--decrypt"}, "--password-is-hex-key", hexKey)
	return job(in, append(a, out)...)
}

// CopyEncryptionJob writes in to out with the encryption of from, as
// --copy-encryption does, with the password of fromPasswordFile.
func CopyEncryptionJob(in Input, out, from, fromPasswordFile string) Job {
	a := []string{"--copy-encryption=" + operand(from)}
	if fromPasswordFile != "" {
		a = append(a, secret("--encryption-file-password=", fromPasswordFile))
	}
	return job(in, append(a, out)...)
}

// Attach holds the options of --add-attachment. Dates are PDF dates.
type Attach struct {
	File, Key, Filename, Description, MimeType string
	Created, Modified                          string
	Replace                                    bool
}

// AttachJob writes in to out with the file attached.
func AttachJob(in Input, out string, o Attach) Job {
	a := []string{"--add-attachment", operand(o.File)}
	a = value(a, "--key", o.Key)
	a = value(a, "--filename", o.Filename)
	a = value(a, "--description", o.Description)
	a = value(a, "--mimetype", o.MimeType)
	a = value(a, "--creationdate", o.Created)
	a = value(a, "--moddate", o.Modified)
	a = when(a, "--replace", o.Replace)
	return job(in, append(append(a, "--"), out)...)
}

// DetachJob writes in to out without the attachment key.
func DetachJob(in Input, out, key string) Job {
	return job(in, "--remove-attachment="+key, out)
}

// CopyAttachmentsJob writes in to out with the attachments of from, each key
// with prefix. The password of fromPasswordFile follows the file, as the
// topic copy-attachments of qpdf says.
func CopyAttachmentsJob(in Input, out, from, prefix, fromPasswordFile string) Job {
	a := []string{"--copy-attachments-from", operand(from)}
	if fromPasswordFile != "" {
		a = append(a, secret("--password=", fromPasswordFile))
	}
	a = value(a, "--prefix", prefix)
	return job(in, append(append(a, "--"), out)...)
}
