// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package cri_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/cri"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	criseccompresource "github.com/siderolabs/talos/pkg/machinery/resources/cri"
	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
)

const seccompProfilesMountStatusID = "cri.SeccompProfileFileController-/var/lib/kubelet/seccomp/profiles"

func (suite *CRISeccompProfileFileSuite) TestNoKubelet() {
	profile := criseccompresource.NewSeccompProfile("audit.json")
	profile.TypedSpec().Name = "audit.json"
	profile.TypedSpec().Value = map[string]any{"defaultAction": "SCMP_ACT_LOG"}
	suite.Create(profile)

	suite.Create(block.NewVolumeMountStatus(block.NamespaceName, seccompProfilesMountStatusID))

	profilePath := suite.seccompProfilesDirectory + "/audit.json"

	suite.Never(func() bool {
		_, err := os.Stat(profilePath)

		return err == nil
	}, 500*time.Millisecond, 100*time.Millisecond, "profile must not be written while the kubelet is disabled")

	ctest.AssertNoResource[*block.VolumeMountRequest](suite, seccompProfilesMountStatusID)

	suite.Create(k8s.NewKubeletSpec(k8s.NamespaceName, k8s.KubeletID))

	ctest.AssertResources(suite, []string{
		"cri.SeccompProfileFileController-/var/lib",
		"cri.SeccompProfileFileController-KUBELET",
		"cri.SeccompProfileFileController-/var/lib/kubelet/seccomp",
		seccompProfilesMountStatusID,
	}, func(*block.VolumeMountRequest, *assert.Assertions) {})

	suite.EventuallyWithT(func(collect *assert.CollectT) {
		assert.FileExists(collect, profilePath)
	}, time.Second, 100*time.Millisecond)

	ctest.AssertResource(suite, seccompProfilesMountStatusID, func(ms *block.VolumeMountStatus, asrt *assert.Assertions) {
		asrt.True(ms.Metadata().Finalizers().Has("cri.SeccompProfileFileController"), "the directory must stay mounted while profiles are written")
	})

	_, err := suite.State().Teardown(suite.Ctx(), block.NewVolumeMountStatus(block.NamespaceName, seccompProfilesMountStatusID).Metadata())
	suite.Require().NoError(err)

	ctest.AssertResource(suite, seccompProfilesMountStatusID, func(ms *block.VolumeMountStatus, asrt *assert.Assertions) {
		asrt.True(ms.Metadata().Finalizers().Empty(), "a torn down mount must be released so it can be unmounted")
	})
}

func (suite *CRISeccompProfileFileSuite) TestReconcileSeccompProfileFile() {
	suite.Create(k8s.NewKubeletSpec(k8s.NamespaceName, k8s.KubeletID))
	suite.Create(block.NewVolumeMountStatus(block.NamespaceName, seccompProfilesMountStatusID))

	for _, tt := range []struct {
		seccompProfileName  string
		seccompProfileValue map[string]any
	}{
		{
			seccompProfileName: "audit.json",
			seccompProfileValue: map[string]any{
				"defaultAction": "SCMP_ACT_LOG",
			},
		},
		{
			seccompProfileName: "deny.json",
			seccompProfileValue: map[string]any{
				"defaultAction": "SCMP_ACT_ERRNO",
			},
		},
	} {
		seccompProfiles := criseccompresource.NewSeccompProfile(tt.seccompProfileName)
		seccompProfiles.TypedSpec().Name = tt.seccompProfileName
		seccompProfiles.TypedSpec().Value = tt.seccompProfileValue
		suite.Create(seccompProfiles)

		suite.EventuallyWithT(func(collect *assert.CollectT) {
			asrt := assert.New(collect)

			if !asrt.FileExists(suite.seccompProfilesDirectory + "/" + tt.seccompProfileName) {
				return
			}

			seccompProfileContent, err := os.ReadFile(suite.seccompProfilesDirectory + "/" + tt.seccompProfileName)
			asrt.NoError(err)

			expectedSeccompProfileContent, err := json.Marshal(tt.seccompProfileValue)
			asrt.NoError(err)

			asrt.Equal(seccompProfileContent, expectedSeccompProfileContent)
		}, time.Second, 100*time.Millisecond)
	}

	// create a directory and file manually in the seccomp profile directory
	// ensure that the controller deletes the manually created directory/file
	// also ensure that an update doesn't update existing files timestamp
	suite.Require().NoError(os.Mkdir(suite.seccompProfilesDirectory+"/test", 0o755))
	suite.Require().NoError(os.WriteFile(suite.seccompProfilesDirectory+"/test.json", []byte("{}"), 0o644))

	// a stale symlink must be removed, not followed
	victimPath := suite.T().TempDir()
	suite.Require().NoError(os.WriteFile(filepath.Join(victimPath, "victim.json"), []byte("{}"), 0o644))
	suite.Require().NoError(os.Symlink(victimPath, suite.seccompProfilesDirectory+"/stale-link"))

	auditJSONSeccompProfile, err := os.Stat(suite.seccompProfilesDirectory + "/audit.json")
	suite.Require().NoError(err)

	// delete deny.json resource
	suite.Require().NoError(suite.State().Destroy(suite.Ctx(), resource.NewMetadata(criseccompresource.NamespaceName, criseccompresource.SeccompProfileType, "deny.json", resource.VersionUndefined)))

	suite.EventuallyWithT(func(collect *assert.CollectT) {
		asrt := assert.New(collect)

		auditJSONSeccompProfileAfterUpdate, err := os.Stat(suite.seccompProfilesDirectory + "/audit.json")
		if !asrt.NoError(err) {
			return
		}

		asrt.Equal(auditJSONSeccompProfile.ModTime(), auditJSONSeccompProfileAfterUpdate.ModTime())
	}, 1*time.Second, 100*time.Millisecond)

	suite.EventuallyWithT(func(collect *assert.CollectT) {
		asrt := assert.New(collect)

		asrt.NoFileExists(suite.seccompProfilesDirectory + "/deny.json")
		asrt.NoFileExists(suite.seccompProfilesDirectory + "/test.json")
		asrt.NoFileExists(suite.seccompProfilesDirectory + "/stale-link")
		asrt.FileExists(filepath.Join(victimPath, "victim.json"))
		asrt.NoDirExists(suite.seccompProfilesDirectory + "/test")
	}, 1*time.Second, 100*time.Millisecond)
}

func TestSeccompProfileFileSuite(t *testing.T) {
	s := &CRISeccompProfileFileSuite{}

	s.AfterSetup = func(suite *ctest.DefaultSuite) {
		s.seccompProfilesDirectory = suite.T().TempDir()

		suite.Require().NoError(suite.Runtime().RegisterController(&cri.SeccompProfileFileController{
			SeccompProfilesDirectory: s.seccompProfilesDirectory,
		}))
	}

	suite.Run(t, s)
}

type CRISeccompProfileFileSuite struct {
	ctest.DefaultSuite

	seccompProfilesDirectory string
}
