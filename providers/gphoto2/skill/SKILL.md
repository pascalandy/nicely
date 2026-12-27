---
name: gphoto2
description: List, transfer and delete files in a Directory Browse camera, manage folders and discover cameras and ports.
---

# gphoto2

Requires gphoto2 2.5.32 and no account. Discovery lists host capabilities. File and folder commands open a local directory as a Directory Browse camera. They work one level at a time. Use a trusted directory without symbolic links and keep it unchanged during a transfer.

List files again before deleting by number. A deletion requires explicit force. Preview writes first. Imports skip existing names and can leave earlier downloads in place on failure. Uploads require a new name. Downloads require nonempty files.

- Use `ncly gphoto2 camera detect` to detect connected cameras
- Use `ncly gphoto2 camera list` to list supported camera models
- Use `ncly gphoto2 port list` to list available ports
- Use `ncly gphoto2 folder list` to list camera folders
- Use `ncly gphoto2 file list` to list numbered files
- Use `ncly gphoto2 file count` to count camera files
- Use `ncly gphoto2 file info` to inspect one numbered file
- Use `ncly gphoto2 file download` to download one numbered file
- Use `ncly gphoto2 file import` to download all files and skip existing names
- Use `ncly gphoto2 file upload` to upload one file under its original name
- Use `ncly gphoto2 folder create` to create a camera folder
- Use `ncly gphoto2 folder delete` to remove an empty camera folder
- Use `ncly gphoto2 file delete` to delete one numbered camera file
