"""Return the complete text matrix for comparison with VisiData."""
import json
import sys

fmt, path = sys.argv[1:]
try:
    if fmt in ("xml", "html"):
        from lxml import etree
    elif fmt == "xlsx":
        import openpyxl
    elif fmt == "npy":
        import numpy
    elif fmt == "parquet":
        import pyarrow.parquet as parquet
    elif fmt == "arrow":
        import pyarrow.ipc as ipc
except ImportError:
    sys.exit(78)

if not path:
    print("[]")
    sys.exit()


def require(ok):
    if not ok:
        sys.exit(2)


def markup():
    parser = etree.XMLParser(resolve_entities=False, load_dtd=False, no_network=True)
    tree = etree.parse(path, parser)
    root = tree.getroot()
    require(not tree.docinfo.doctype and not root.attrib and len(root) > 0)
    require(root.getprevious() is None and root.getnext() is None)
    for node in root.iter():
        require(not node.nsmap and not (node.tail or "").strip())
        if len(node):
            require(not (node.text or "").strip())
    if fmt == "xml":
        require(root.tag == "rows")
        names = list(root[0].attrib)
        require(names)
        rows = [["tag", "children", "text", *names], ["rows", str(len(root)), "", *([""] * len(names))]]
        for row in root:
            require(row.tag == "row" and not len(row) and not row.text and list(row.attrib) == names)
            rows.append(["row", "0", "", *row.attrib.values()])
        return rows
    require(root.tag == "table")
    rows = []
    for row in root:
        require(row.tag == "tr" and not row.attrib and len(row))
        for cell in row:
            require(cell.tag == ("td" if rows else "th") and not cell.attrib and not len(cell))
        rows.append([cell.text or "" for cell in row])
    return rows


if fmt in ("xml", "html"):
    rows = markup()
elif fmt == "xlsx":
    book = openpyxl.load_workbook(path, read_only=True)
    require(len(book.sheetnames) == 1)
    rows = []
    for row in book.active.rows:
        require(all(cell.data_type == "s" for cell in row))
        rows.append([cell.value for cell in row])
elif fmt == "npy":
    data = numpy.load(path, allow_pickle=False)
    rows = [list(data.dtype.names), *data.tolist()]
else:
    table = parquet.read_table(path) if fmt == "parquet" else ipc.open_file(path).read_all()
    rows = [table.column_names, *zip(*(col.to_pylist() for col in table.columns))]
require(all(isinstance(value, str) for row in rows for value in row))
print(json.dumps(rows, ensure_ascii=False))
