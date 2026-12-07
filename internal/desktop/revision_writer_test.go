package desktop

import (
	"errors"
	"testing"
)

func TestRevisionWriterAcknowledgesOnlySuccessfulWrites(t *testing.T) {
	var w revisionWriter
	var actual []rune
	send := func(edit textRevision) (bool,error) {
		actual=append(actual[:len(actual)-edit.erase],[]rune(edit.append)...)
		return true,nil
	}
	for round:=0;round<3;round++ {
		w=revisionWriter{}
		actual=nil
		for i,step:=range revisionScenario {
			ok,err:=w.apply(step.text,send)
			if !ok||err!=nil||string(actual)!=step.text { t.Fatalf("round %d step %d: %q, %v, %v",round,i,actual,ok,err) }
		}
	}
	w=revisionWriter{}
	if ok,err:=w.apply("Una parola",func(textRevision)(bool,error){return false,nil});ok||err!=nil||w.text!="" {t.Fatal("deferred edit acknowledged")}
	if ok,err:=w.apply("Una frase",func(e textRevision)(bool,error){
		if e.erase!=0||e.append!="Una frase"{t.Fatalf("bad edit: %+v",e)}
		return true,nil
	});!ok||err!=nil{t.Fatal("deferred text not replaceable")}
	if _,err:=w.apply("Altra frase",func(textRevision)(bool,error){return false,errors.New("partial input")});err==nil{t.Fatal("input failure ignored")}
	if _,err:=w.apply("Altra frase",func(textRevision)(bool,error){t.Fatal("uncertain write retried");return true,nil});err==nil{t.Fatal("failed session reused")}
}
