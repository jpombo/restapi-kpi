package service

import (
	"sync"
	"testing"
)

// FR-017 / research R2: claim por instância — TryClaim concede uma única vez
// por KPI e Release libera; concorrência concede exatamente um vencedor.

func TestTryClaim_ConcedeUmaVez(t *testing.T) {
	// Limpa o estado singleton para isolar o teste.
	Release(9001)

	if !TryClaim(9001) {
		t.Fatal("primeira tentativa deveria conceder o claim")
	}
	if TryClaim(9001) {
		t.Fatal("segunda tentativa não deveria conceder claim já ocupado")
	}

	Release(9001)
	if !TryClaim(9001) {
		t.Fatal("após Release a nova tentativa deveria conceder novamente")
	}
	Release(9001)
}

func TestTryClaim_KPIsIndependentes(t *testing.T) {
	Release(9002)
	Release(9003)
	defer func() {
		Release(9002)
		Release(9003)
	}()

	if !TryClaim(9002) {
		t.Fatal("KPI 9002 deveria ser claimável")
	}
	if !TryClaim(9003) {
		t.Fatal("KPI 9003 deveria ser claimável mesmo com 9002 ocupado")
	}
	if TryClaim(9002) {
		t.Fatal("KPI 9002 deveria continuar ocupado")
	}
}

func TestTryClaim_ConcorrenciaExatamenteUmVencedor(t *testing.T) {
	const kpiID = uint32(9004)
	Release(kpiID)
	defer Release(kpiID)

	const goroutines = 2
	venceu := make(chan bool, goroutines)
	var inicio sync.WaitGroup
	inicio.Add(1)

	var largada sync.WaitGroup
	largada.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func() {
			largada.Done()
			inicio.Wait()
			venceu <- TryClaim(kpiID)
		}()
	}
	largada.Wait()
	inicio.Done()

	ganhou := 0
	for i := 0; i < goroutines; i++ {
		if <-venceu {
			ganhou++
		}
	}
	if ganhou != 1 {
		t.Fatalf("esperava exatamente 1 vencedor, obteve %d", ganhou)
	}
}
