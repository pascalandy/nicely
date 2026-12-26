---
name: gifsicle
description: Edit a local GIF image or animation, such as making a GIF smaller, resizing, cropping, or turning it, changing its speed or loop, joining images into an animation, or taking frames out of one.
---

# gifsicle

gifsicle is a free, local editor of GIF images and animations. It needs no account or key. Version 1.100 or newer of `gifsicle` is required.

- Start with `ncly gifsicle info`. It gives the size, the frames, their delays, the loop, and the colors, so you can choose the next command
- To make a GIF smaller, use `optimize` first. It keeps every shown pixel. When that is not enough, add its loss, then lower the number of `colors`, then `resize`
- To make an animation from single GIFs, use `merge` with a delay and a loop. For PNG or JPEG images or a video, use another provider, because gifsicle reads only GIFs
- To change some frames, use `select`, `delete`, `insert`, `append`, or `replace`. To save each frame in its own file, use `explode`
- The frames that `select`, `delete`, `insert`, `append`, `replace`, `merge`, and `explode` write are whole pictures, so the result can be larger. Run `optimize` on it as the last step
- To put one GIF on top of another, `merge` them, then `select` the last frame
- When you join GIFs of different sizes, a smaller frame shows on top of the picture before it. `resize` them to one size first
- `recolor` changes one color exactly. `colormap` changes the whole color table, slot by slot. `palette` moves the whole GIF to other colors, such as gray

Read these keys of the answer:

- `same_frames` is true when a viewer shows the wanted frames, pixel by pixel. After a lossy command, false is normal. After another command, look at the result before you use it
- `messages` holds the warnings of gifsicle

Each call reads its inputs and writes to a new path, never in place. An existing output needs `--force`. A file that another program changes during the work is kept, with `GIFSICLE_OUTPUT_CONFLICT`. `explode` looks at all its files before it writes the first one. A change after that moment can leave some files written. Run `--dry-run` first: it makes the same GIF in a private folder, so it gives the size and the refusals of the real run.

`GIFSICLE_TOO_COMPLEX` means that the frames have too many colors to become whole pictures. Lower them with `colors` to 255, then try again.
