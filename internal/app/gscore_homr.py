# gscore_homr.py — how gscore starts the homr shipped beside it
# gscore - a musical score editor
#
# (C) Copyright 2026 Sebastien Tricaud
#
# Permission is hereby granted, free of charge, under the terms of the MIT
# licence; see the LICENSE file at the root of this repository.
#
# homr's own files are as PyPI ships them. This starts it with four things
# changed while it runs. The first two are so that one staff homr cannot
# read does not cost the whole page, the third so that one page does not
# cost the whole score, and the fourth so that a part printed twice on its
# page is read once:
#
#   1. Two staves side by side on one line — a coda set to the right of the
#      last line of the piece — are each other's nearest neighbour above and
#      below, so the strip of page cut out for the second came out with its
#      bottom over its top, and OpenCV refused to resize nothing ("inv_scale_x
#      > 0 in function 'resize'"). Such a strip is cut by the staff's own
#      height instead.
#
#   2. A staff that still fails is left out and said so, and the staves
#      that were read are written. homr already knows how to carry on past
#      an empty staff; it had no way to get there from an error.
#
#   3. A page homr finds no staves on — a page of cymbals written on one
#      line, a title page, a blank — is left out and said so, and the pages
#      that were read are joined. Ten parts chosen together used to be
#      refused whole for the one page among them.
#
#   4. A band part is often printed twice on its sheet, one copy over the
#      other, to be cut in two. Read as it stands that is every bar of the
#      piece twice. Where the lower part of a page is the upper part again,
#      ink for ink, only the upper copy is read, and that is said too.

import faulthandler
import os
import sys
import xml.etree.ElementTree as ET

# Before anything with native code in it is loaded: a crash in one of those
# libraries — the ONNX runtime, OpenCV, the PDF renderer — kills the process
# without a word, and on Windows all gscore had to show for it was "exit
# status 0xc0000005". With this the Python stack at the moment of the crash
# is written to stderr, which says which of them it was. (The environment
# variable would do the same, but the interpreter is started with -I, which
# ignores it.)
faulthandler.enable()

import cv2  # noqa: E402
import numpy as np

import homr.main as homr_main
import homr.staff_parsing as staff_parsing
from homr.main import main
from homr.relieur import process_concat

_region = staff_parsing._calculate_region
_parse = staff_parsing.parse_staff_image


def calculate_region(staff, regions):
    region = _region(staff, regions)
    if region[3] > region[1]:
        return region
    margin = 4 * staff.average_unit_size
    return np.array(
        [region[0], int(max(staff.min_y - margin, 0)), region[2], int(staff.max_y + margin)]
    )


def parse_staff_image(debug, index, *args, **kwargs):
    try:
        return _parse(debug, index, *args, **kwargs)
    except Exception as e:  # noqa: BLE001 - whatever it was, the page goes on
        print("Could not read staff", index, "and left it out:", e, file=sys.stderr)
        return []


# How alike the two halves have to be, as the share of one copy's ink the
# other has in the same place: the whole copy, and its heading on its own.
# Two printings of one part are the same to the pixel but for where the
# renderer rounded. The first and second trumpet set out alike on one page
# are not — the notes sit elsewhere — and neither are two lines of a groove
# under a single title, which is what the heading is asked about.
COPY_ALIKE = 0.95
HEADING_ALIKE = 0.85


def second_copy(image):
    """The row a second printing of the same page starts at, or None."""
    gray = cv2.cvtColor(image, cv2.COLOR_BGR2GRAY) if image.ndim == 3 else image
    if gray.shape[0] < 200 or gray.shape[1] < 200:
        return None
    scale = 640.0 / gray.shape[1]
    small = cv2.resize(gray, None, fx=scale, fy=scale, interpolation=cv2.INTER_AREA)
    ink = (small < 0.8 * np.median(small)).astype(np.uint8)
    rows = ink.sum(axis=1).astype(np.float64)
    inked = np.flatnonzero(rows)
    if inked.size == 0:
        return None
    top, bottom = int(inked[0]), int(inked[-1]) + 1
    height = bottom - top
    if height < 100:
        return None

    # How far down the second copy would be: the distance at which the
    # page's ink, counted row by row, lies over itself best. That is only
    # where to look — a scan's two copies are a row out as often as not, and
    # the count agrees with itself poorly for it.
    best, guess = 0.0, 0
    for s in range(int(0.35 * height), int(0.65 * height)):
        a, b = rows[top : bottom - s], rows[top + s : bottom]
        if a.std() == 0 or b.std() == 0:
            continue
        r = float(np.corrcoef(a, b)[0, 1])
        if r > best:
            best, guess = r, s
    if guess == 0:
        return None

    # Whether it is one: the two as pictures, each allowed to be a pixel out.
    near = np.ones((3, 3), np.uint8)

    def alike(a, b):
        if a.sum() == 0 or b.sum() == 0:
            return 0.0
        return min(
            float((a & cv2.dilate(b, near)).sum()) / float(a.sum()),
            float((b & cv2.dilate(a, near)).sum()) / float(b.sum()),
        )

    def halves(s):
        length = bottom - top - s
        return ink[top : top + length], ink[top + s : top + s + length]

    shift = max(range(guess - 2, guess + 3), key=lambda s: alike(*halves(s)))
    first, second = halves(shift)
    heading = max(len(first) // 8, 8)
    if alike(first, second) < COPY_ALIKE:
        return None
    if alike(first[:heading], second[:heading]) < HEADING_ALIKE:
        return None
    return int((top + shift - 1) / scale)


def keep_one_copy(image_file):
    """Cuts a page that carries its music twice down to the first copy."""
    image = cv2.imread(image_file)
    if image is None:
        return
    row = second_copy(image)
    if row is None:
        return
    cv2.imwrite(image_file, image[:row])
    print("Read one of the two copies of the music on page", image_file, file=sys.stderr)


def run_homr(images, config, xml_generator_args):
    homr_main.eprint("Merging", len(images), "files:", images)
    read = []
    for image_file in images:
        homr_main.eprint("=========================================")
        try:
            keep_one_copy(image_file)
        except Exception as e:  # noqa: BLE001 - the page is read as it stands
            homr_main.eprint("Did not look for a second copy on", image_file, ":", e)
        try:
            read.append(homr_main.process_image(image_file, config, xml_generator_args))
            homr_main.eprint("Finished", image_file)
        except Exception as e:  # noqa: BLE001 - whatever it was, the score goes on
            print("Could not read page", image_file, "and left it out:", e, file=sys.stderr)
    if not read:
        raise Exception("no page could be read")

    # gscore looks for the music beside the first page it sent, whichever
    # page turned out to be the first that could be read.
    output = os.path.splitext(images[0])[0] + ".musicxml"
    if len(read) == 1:
        if read[0] != output:
            os.replace(read[0], output)
        return
    joined, _, _ = process_concat(read)
    for path in read:
        if os.path.exists(path):
            os.remove(path)
    ET.ElementTree(joined).write(output, encoding="UTF-8", xml_declaration=True)
    homr_main.eprint(f"Saved the generated musicxml at {output}")


staff_parsing._calculate_region = calculate_region
staff_parsing.parse_staff_image = parse_staff_image
homr_main.run_homr = run_homr

if __name__ == "__main__":
    main()
