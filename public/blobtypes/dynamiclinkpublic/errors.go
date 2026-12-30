/*
Copyright © 2026 Bartłomiej Święcki (byo)

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package dynamiclinkpublic

import (
	"fmt"

	"github.com/cinode/go-core/public/blobtypes"
)

var (
	ErrInvalidDynamicLinkData = fmt.Errorf(
		"%w for dynamic link",
		blobtypes.ErrValidationFailed,
	)
	ErrInvalidDynamicLinkDataReservedByte = fmt.Errorf(
		"%w: invalid value of the reserved byte",
		ErrInvalidDynamicLinkData,
	)
	ErrInvalidDynamicLinkDataBlobName = fmt.Errorf(
		"%w: blob name mismatch",
		ErrInvalidDynamicLinkData,
	)
	ErrInvalidDynamicLinkDataSignature = fmt.Errorf(
		"%w: signature mismatch",
		ErrInvalidDynamicLinkData,
	)
	ErrInvalidDynamicLinkDataTruncated = fmt.Errorf(
		"%w: data truncated",
		ErrInvalidDynamicLinkData,
	)
	ErrInvalidDynamicLinkDataBlockSize = fmt.Errorf(
		"%w: block size too large",
		ErrInvalidDynamicLinkData,
	)
	ErrInvalidDynamicLinkPublicKey = fmt.Errorf(
		"%w: invalid public key",
		ErrInvalidDynamicLinkData,
	)
	ErrInvalidDynamicLinkPrivateKey = fmt.Errorf(
		"%w: invalid private key",
		ErrInvalidDynamicLinkData,
	)
)
