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

package testvectors

import (
	"github.com/cinode/go-core/internal/cutl"
	"github.com/cinode/go-core/public/base58"
	"github.com/cinode/go-core/public/blob"
)

// DatastoreBlob is a valid blob dataset that can be stored in a datastore
type DatastoreBlob struct {
	// Name of the blob
	Name *blob.Name
	// Data is the dataset to be sent to the Update method of the datastore
	Data []byte
	// Expected is the content of the blob visible after reading the dataset
	// through the public layer (for static blobs - the data itself,
	// for dynamic links - the encrypted link data).
	Expected []byte
}

func b58(s string) []byte {
	ret, err := base58.Decode(s)
	cutl.PanicIfError(err)
	return ret
}

func nameFromString(s string) *blob.Name {
	ret, err := blob.NameFromString(s)
	cutl.PanicIfError(err)
	return ret
}

// DatastoreBlobs contains a set of valid static and dynamic link blobs.
//
// Generated with the testvectors/generator tool (separate module), do not edit
//
//nolint:lll // test data vectors
var DatastoreBlobs = []DatastoreBlob{
	{
		nameFromString("KDc2ijtWc9mGxb5hP29YSBgkMLH8wCWnVimpvP3M6jdAk"),
		b58("3A836b"),
		b58("3A836b"),
	},
	{
		nameFromString("BG8WaXMAckEfbCuoiHpx2oMAS4zAaPqAqrgf5Q3YNzmHx"),
		b58("AXG4Ffv"),
		b58("AXG4Ffv"),
	},
	{
		nameFromString("2GLoj4Bk7SvjQngCT85gxWRu2DXCCjs9XWKsSpM85Wq3Ve"),
		b58(""),
		b58(""),
	},
	{
		nameFromString("251SEdnHjwyvUqX1EZnuKruta4yHMkTDed7LGoi3nUJwhx"),
		b58("1DhLfjA9ij9QFBh7J8ysnN3uvGcsNQa7vaxKEwbYEMSEXuZbgyCtUAn5FhadZHuh7wergdpyrfuDX2TpddoWtu14HkVkFQsuHzNuPg3LAuyhQwiuKDxLtmjWkDExx651o7Gun8VYkbDVPvabYSa2Kgbei59YyUKhRztrfySngpUr17HDn38e6RT9hmmkfL8jL8FiTsqrkFgxCYKQXaBkHQBswy7rWUgP8kT65wJdAgXykW2WwyyNMKtYUiX2iLGGNDfbt4EFiJAQbPZJBtEdwnhP66hM"),
		b58("9VBV1V9DJ2uqDd99zZaCsuQp6v95vwsfuty2wGQKDPZTg4cmbRqZUgZzJkgEJWk6ps2z87M5zRQ4FisjcskpSZoSxZL4Zjpb"),
	},
	{
		nameFromString("27vP1JG4VJNZvQJ4Zfhy3H5xKugurbh89B7rKTcStM9guB"),
		b58("1eE2wp1836WtQmEbjdavggJvFPU7dZbQQH5EBS2LwBL2rYjArM9mjvWFEGSfXrQCHscqdGy68exskkPXpGko2HezEAoz4UyQevHphVR5QP1JdLYYmAb4yA63bSznXz6osc8EyxvcKtLGoyfss7omAwrtGLeq1NNiYniXBiJJtuJxtKanw4GAPzn8mpoqhmZQFd36VV5MtLNFpTz5S8ke7MZSkCRKYLJutBxev9fZ5xvt2gqYWEQizWgV691juLC4FA5H82cBq2ZKwUwF4ad1JVcu822AA"),
		b58("PKfeHiNXhYXvq4nu6QKyVTgAXwiLBBJWg6LgZvpgMY82TU5WBBFMdTZQs18kD4iVpkGzH4fjupcRFZJVwJ6rouakMJF6mtvk6"),
	},
	{
		nameFromString("e3T1HcdDLc73NHed2SFu5XHUQx5KDwgdAYTMmmEk2Ekqm"),
		b58("1yULPpEx3gjpKNBLCEzb2oj2xRcdGfr88CztgfYfEipBGiJCijqWBEEmVAQJ4F33AoJyYkq9Rmj6n9ChngFR7TP8jHjddQM2sKqyDi1NUAmWi7TdGCh79FXTGR12r1RNoNPfqUVv1YZjyNsCgw5cN9WetWgoj5jbdxrqkyq3UjnqM1gEfazdKCyfvWurWr3aWRy4GxQuAQDxfccpSkBxVfzchb4CyRftPt28Lc85g4qGA3oHiLDrwh1qX29gFuZqse8Nq3rLsTUT5vNiLbd1Kr"),
		b58("ULEdmCvFAc593MMZ1Yyd6etYP6ofZE8jE41hLWp7mUUs2DyfP3y9BguoyNLK5KumSLqy6vWDGG81CnMkqa8iaiL1jz"),
	},
}

// DynamicLinkPropagation contains consecutive versions of the same dynamic link,
// each next one must win over all previous ones when applying the forward
// progress rule.
//
//nolint:lll // test data vectors
var DynamicLinkPropagation = []DatastoreBlob{
	{
		nameFromString("GUnL66Lyv2Qs4baxPhy59kF4dsB9HWakvTjMBjNGFLT6g"),
		b58("17Jk3QJMCABypJWuAivYwMi43gN1KxPVy3qg1e4HYQFe8BCQPVm6GX8cQX3eKBQ2zdmzs9wRqESbGzCELdM9Kn7RoNmJiA7LY7hg66iPrWGfikzhJtRfFqS7eXs4ohLqbcaNXQt3i36JSxkeriTJBCEuzi86uAUqL9oJm5uqQJ7QBehXPDX7pjFZGi3QKA1JfPwsJUsZEwwfJPX2jhsZHDCgnpdRJoVaGQ6zj3u9PVoTCNqiy5m534o6Dejer4yJQWxvxeNJcRgyoCGRek1ByQGyChziW"),
		b58("PiS95EiCcNaz4dkpMGYd1hSjPzTR28Rx7nTWwb8yocFVLVJoVWoqHjE8u9FtrSfB9qUufCHHRaS95oKmFE9WTrdNRr5zkQ5xn"),
	},
	{
		nameFromString("GUnL66Lyv2Qs4baxPhy59kF4dsB9HWakvTjMBjNGFLT6g"),
		b58("17Jk3QJMCABypJWuAivYwMi43gN1KxPVy3qg1e4HYQFe8BCQPVm6GX8aKUfQY1JGDimnrVjYEythtb2CP3SrmYzHf3typ12JKUuCcrHThgZodib6AjLrhV4qZFpqX2DcRscG1oHGX13Tyny8FhGTPio6mgHYze27vPpcNFbp1jx5ETXCTHuur9UpAfag1FSakh8CnKayFegQKEav5rfbfb75Y7hnovYncSPTcerdTnFyVqjDSXNhYophu1o8Nupffv6xpeMJMmcUDWhmm5ofWDpew7x7y"),
		b58("GVqyiBNhD53H64AjZHs2hR631JBR7PcDRLSsk6mTaofpFDfZnWWGt6hHsonfW1jUFV4h87cVrQKB6kyKVkPisED1PY22bjGwR"),
	},
	{
		nameFromString("GUnL66Lyv2Qs4baxPhy59kF4dsB9HWakvTjMBjNGFLT6g"),
		b58("17Jk3QJMCABypJWuAivYwMi43gN1KxPVy3qg1e4HYQFe8BCQPVm6GX8aApx2qggEBaUKFT9T3MNwPAicht7Zjiw1Crm2ffEvxFWPupKCcGea11YG4x3NsF2u57V3Z82bhBMfXFHDPywnLnBBx3SQe688vNitGiLzyjBqH9oMCaD3oVKdyKNtE9DmNuTgCRSTnj31FiAaWWzHtqMbVqxNToVp78hhkWudpJDiqJM1Z7DNPK8RGjYDNBrtcbzxfBk4gbSL9usgAGgV7Ty3fiDAmUx8RG2vk"),
		b58("RNffUTysjj6v8JgFbNqpUL9CvnLjiDzM9fehH89p7iTFNXQtDjng1woWPnvUDvuZXSTsxw2ndUo6rfPFpZVuip29ZakLbu49n"),
	},
}
