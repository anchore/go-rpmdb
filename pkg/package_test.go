package rpmdb

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPackageInfo_InstalledFileNames(t *testing.T) {
	tests := []struct {
		name    string
		pkg     *PackageInfo
		want    []string
		wantErr string
	}{
		{
			name: "valid indexes",
			pkg: &PackageInfo{
				Name:       "valid",
				BaseNames:  []string{"a", "b"},
				DirIndexes: []int32{0, 1},
				DirNames:   []string{"/usr/bin/", "/usr/lib/"},
			},
			want: []string{"/usr/bin/a", "/usr/lib/b"},
		},
		{
			name: "positive out-of-range dir index",
			pkg: &PackageInfo{
				Name:       "positive-oob",
				BaseNames:  []string{"a"},
				DirIndexes: []int32{5},
				DirNames:   []string{"/usr/bin/"},
			},
			wantErr: "invalid rpm positive-oob",
		},
		{
			name: "negative dir index -1",
			pkg: &PackageInfo{
				Name:       "negative-oob",
				BaseNames:  []string{"a"},
				DirIndexes: []int32{-1},
				DirNames:   []string{"/usr/bin/"},
			},
			wantErr: "invalid rpm negative-oob",
		},
		{
			name: "negative dir index MinInt32",
			pkg: &PackageInfo{
				Name:       "min-int32-oob",
				BaseNames:  []string{"a"},
				DirIndexes: []int32{math.MinInt32},
				DirNames:   []string{"/usr/bin/"},
			},
			wantErr: "invalid rpm min-int32-oob",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.pkg.InstalledFileNames()
			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
