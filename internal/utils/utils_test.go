package utils_test

import (
	"testing"

	"github.com/thegorangers/migraine/internal/utils"
)

func TestCalcH1(t *testing.T) {
	t.Parallel()

	type args struct {
		content []byte
	}

	tests := []struct {
		name string
		args args
		want string
	}{
		{
			name: "123",
			args: args{
				content: []byte("123"),
			},
			want: "h1:pmWkWSBCL51Bfkhn79xPuKBKHz//H6B+mY6G9/eieuM=",
		},
		{
			name: "321",
			args: args{
				content: []byte("321"),
			},
			want: "h1:jSPPbIboNKeqbt7VTCbOK7LnSQNTjGG91dIZeZerL3I=",
		},
		{
			name: "3 2 1",
			args: args{
				content: []byte("3 2 1"),
			},
			want: "h1:jSPPbIboNKeqbt7VTCbOK7LnSQNTjGG91dIZeZerL3I=",
		},
		{
			name: "3 2 1 ",
			args: args{
				content: []byte("3 2 1 "),
			},
			want: "h1:jSPPbIboNKeqbt7VTCbOK7LnSQNTjGG91dIZeZerL3I=",
		},
		{
			name: " 3 2 1 ",
			args: args{
				content: []byte(" 3 2 1 "),
			},
			want: "h1:jSPPbIboNKeqbt7VTCbOK7LnSQNTjGG91dIZeZerL3I=",
		},
		{
			name: " ab c",
			args: args{
				content: []byte(" ab c"),
			},
			want: "h1:ungWv48Bz+pBQUDeXa4iI7ADYaOWF3qctBD/YfIAFa0=",
		},
		{
			name: " ba c",
			args: args{
				content: []byte(" ba c"),
			},
			want: "h1:JopssP2hxvhyr5+tpuKJ8xq+uKnC4YEE7ymmXwiYRI0=",
		},
		{
			name: " aB c",
			args: args{
				content: []byte(" aB c"),
			},
			want: "h1:UW3YVOxCtbmSiIz6h64W4mCGT14FHgRc19fAtF6svrI=",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := utils.CalcH1(tt.args.content); got != tt.want {
				t.Errorf("CalcH1() = %v, want %v", got, tt.want)
			}
		})
	}
}
