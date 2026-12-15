//go:build !minimal && !tygo_no_fs

package main

import (
	"os"
	"testing"
)

func TestFiles(t *testing.T) {
	isolate(t)
	t.Chdir(t.TempDir())
	p := compileSource(t, `
 import {readFile, writeFile, readBytes, writeBytes, fileSize, joinPath, entries} from "std/fs";
 function main():Result<bool,string> {
   let path=joinPath(".","demo");
   writeFile(path,"a\x00b")?;
   let bytes=readBytes(path)?;
   assert(length(bytes)==3 && bytes[1]==0);
   bytes[1]=65;
   writeBytes(path,bytes)?;
   assert(fileSize(path)?==3);
   let words=entries(".")?;
   assert(length(words)==1 && words[0]=="demo");
   assert(readFile(path)?=="aAb");
   return Ok(match(readFile("absent")){Ok(_)=>false,Err(_)=>true});
 }
 `)
	for range 10 {
		if r := p.execute("main").ref.(variant); r.tag != "Ok" || r.v.bits != 1 {
			t.Fatal(r)
		}
	}
	if s := string(must(os.ReadFile("demo"))); s != "aAb" {
		t.Fatal(s)
	}
}
