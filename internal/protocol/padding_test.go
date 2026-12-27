package protocol

import "testing"

func TestPaddedSize(t *testing.T) {
	tests := []struct {
		n    int
		want uint64
	}{
		{0, 256}, {1, 256}, {255, 256}, {256, 272}, {1000, 1024},
		{4095, 4096}, {4096, 4352}, {59391, 59392}, {59392, 61440},
		{1 << 20, 1081344}, {MaxImageBytes, 10747904},
	}
	for _, tt := range tests {
		if got := PaddedSize(tt.n); got != tt.want {
			t.Errorf("PaddedSize(%d) = %d, quiero %d", tt.n, got, tt.want)
		}
	}
}

func TestPropiedadesDelPadding(t *testing.T) {
	var prev uint64
	for n := 0; n <= 1<<20; n += 1 + n/64 {
		b := PaddedSize(n)
		if b < uint64(n)+1 {
			t.Fatalf("PaddedSize(%d) = %d no deja sitio al marcador", n, b)
		}
		if !IsPaddedSize(b) {
			t.Fatalf("PaddedSize(%d) = %d no es una cubeta válida", n, b)
		}
		if b < prev {
			t.Fatalf("PaddedSize no es monótona en %d", n)
		}
		if n >= MinPaddedSize && float64(b) > float64(n+1)*1.12 {
			t.Fatalf("PaddedSize(%d) = %d añade más del 12 %%", n, b)
		}
		prev = b
	}
}

func TestLimitesDeCubetas(t *testing.T) {
	if !IsPaddedSize(MaxInlinePadded) {
		t.Fatal("MaxInlinePadded no es una cubeta")
	}
	if next := PaddedSize(MaxInlinePadded); next+CiphertextOverhead <= 60*1024 {
		t.Fatalf("hay una cubeta mayor (%d) que cabe en 60 KiB", next)
	}
	if MaxBlobPadded != 10747904 {
		t.Fatalf("MaxBlobPadded = %d", MaxBlobPadded)
	}
	for _, b := range []uint64{0, 255, 257, 300, 1001} {
		if IsPaddedSize(b) {
			t.Errorf("%d no debería ser una cubeta", b)
		}
	}
}
