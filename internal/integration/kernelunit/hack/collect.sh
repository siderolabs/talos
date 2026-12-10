#!/bin/sh
# This Source Code Form is subject to the terms of the Mozilla Public
# License, v. 2.0. If a copy of the MPL was not distributed with this
# file, You can obtain one at http://mozilla.org/MPL/2.0/.

# go test -exec invokes this in the package directory with the binary as $3.
set -eu
pkg=${PWD#"$1"/}
while read -r selected_pkg _; do
    if [ "$pkg" = "$selected_pkg" ]; then
        dest="$2/$pkg"
        mkdir -p "$dest"
        cp "$3" "$dest/pkg.test"
        if [ -d testdata ]; then
            cp -R testdata "$dest/"
        fi
        break
    fi
done < "$1/internal/integration/kernelunit/hack/tests.txt"
