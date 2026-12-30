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

package dynamicblobpublic

import (
	"fmt"

	"github.com/cinode/go-core/public/blobtypes"
)

var (
	ErrInvalidDynamicBlobData = fmt.Errorf(
		"%w for dynamic blob",
		blobtypes.ErrValidationFailed,
	)
	ErrInvalidDynamicBlobDataReservedByte = fmt.Errorf(
		"%w: invalid value of the reserved byte",
		ErrInvalidDynamicBlobData,
	)
	ErrInvalidDynamicBlobDataBlobName = fmt.Errorf(
		"%w: blob name mismatch",
		ErrInvalidDynamicBlobData,
	)
	ErrInvalidDynamicBlobDataSignature = fmt.Errorf(
		"%w: signature mismatch",
		ErrInvalidDynamicBlobData,
	)
	ErrInvalidDynamicBlobDataTruncated = fmt.Errorf(
		"%w: data truncated",
		ErrInvalidDynamicBlobData,
	)
	ErrInvalidDynamicBlobDataBlockSize = fmt.Errorf(
		"%w: block size too large",
		ErrInvalidDynamicBlobData,
	)
	ErrInvalidDynamicBlobPublicKey = fmt.Errorf(
		"%w: invalid public key",
		ErrInvalidDynamicBlobData,
	)
	ErrInvalidDynamicBlobPrivateKey = fmt.Errorf(
		"%w: invalid private key",
		ErrInvalidDynamicBlobData,
	)
)
