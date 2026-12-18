package registration

import "strings"

// fieldNames are one-word names somebody may list among their fields, which
// keep their capital. Only words of the shape fieldsForm warns of need to be
// here: `R`, `C++`, `MATLAB` or `JavaScript` are never warned.
//
// The programming languages are those of
// https://en.wikipedia.org/wiki/List_of_programming_languages judged still in
// use, as of December 2026; the rest are tools and names as the list's rows
// write them.
var fieldNames = func() map[string]bool {
	names := map[string]bool{}
	for _, name := range strings.Fields(`
		Ada Agda Apex Ballerina Bash Bend Blockly Bosque Carbon Chapel Clojure
		Crystal Csound Curry Cython Dart Datalog Delphi Eiffel Elixir Elm Erlang
		Factor Flix Forth Fortran Futhark Gleam Go Groovy Hack Halide Harbour
		Haskell Haxe Idris Io Java Julia Jython Kotlin Lasso Lean Logtalk Lua
		Luau Magma Maple Max Maxima Mercury Modelica Mojo Nim Nix Oberon Pascal
		Perl Pharo Pony Processing Prolog Python Racket Raku Red Rocq Ruby Rust
		Scala Scheme Scilab Scratch Simulink Smalltalk Solidity Squeak Stata
		Swift Tcl Vala Verse Xojo Zig

		Autosubmit Cylc Docker Git Javascript Jupyter Linux Mathematica Matlab
		Netlogo Nextflow Rcpp React Shell Singularity Snakemake Typescript`) {
		names[name] = true
	}
	return names
}()
