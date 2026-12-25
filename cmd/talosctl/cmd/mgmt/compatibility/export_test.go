// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package compatibility

// CheckKubernetesCompatibilityForTest exposes checkKubernetesCompatibility for black-box tests.
func CheckKubernetesCompatibilityForTest(talosVersion, k8sVersion, fromK8sVersion string) (string, error) {
	return checkKubernetesCompatibility(talosVersion, k8sVersion, fromK8sVersion)
}
