// Copyright 2013 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package intermediate_representation

// This file defines algorithms related to dominance.

// Dominator tree construction ----------------------------------------
//
// We use the algorithm described in Lengauer & Tarjan. 1979.  A fast
// algorithm for finding dominators in a flowgraph.
// https://doi.acm.org/10.1145/357062.357071
//
// We also apply the optimizations to SLT described in Georgiadis et
// al, Finding Dominators in Practice, Journal of Graph Algorithms and Applications 2006,
// https://jgaa.info/accepted/2006/GeorgiadisTarjanWerneck2006.10.1.pdf
// to avoid the need for buckets of size > 1.

// domInformation contains a BasicBlock's dominance information.
type domInformation struct {
	idom      *BasicBlock   // immediate dominator (parent in domtree)
	children  []*BasicBlock // nodes immediately dominated by this one
	pre, post int32         // pre- and post-order numbering within domtree
}

// buildDominatorTree computes the dominator tree of f using the LT algorithm.
// Precondition: all blocks are reachable (e.g. optimizeBlocks has been run).
//
// The core's dominator tree goes here (#0scefye). This is go/ir's own until static_single_assignment's
// tree, built in go/ir's Successors order, lands on main and is proven equal to it, block for block,
// Recover's second root included; then this function and the domInformation it fills give way to it.
func buildDominatorTree(function *Function) {
	// The step numbers refer to the original LT paper; the
	// reordering is due to Georgiadis.

	// Clear any previous domInformation.
	for _, block := range function.Blocks {
		block.dom = domInformation{}
	}

	blockCount := len(function.Blocks)
	// Allocate space for 5 contiguous [n]*BasicBlock arrays:
	// sdom, parent, ancestor, preorder, buckets.
	space := make([]*BasicBlock, 5*blockCount)
	lengauerTarjan := lengauerTarjanState{
		sdom:     space[0:blockCount],
		parent:   space[blockCount : 2*blockCount],
		ancestor: space[2*blockCount : 3*blockCount],
	}

	// Step 1.  Number vertices by depth-first preorder.
	preorder := space[3*blockCount : 4*blockCount]
	root := function.Blocks[0]
	prenum := lengauerTarjan.dfs(root, 0, preorder)
	recover := function.Recover
	if recover != nil {
		lengauerTarjan.dfs(recover, prenum, preorder)
	}

	buckets := space[4*blockCount : 5*blockCount]
	copy(buckets, preorder)

	// In reverse preorder...
	for index := int32(blockCount) - 1; index > 0; index-- {
		vertex := preorder[index]

		// Step 3. Implicitly define the immediate dominator of each node.
		for bucket := buckets[index]; bucket != vertex; bucket = buckets[bucket.dom.pre] {
			minimumVertex := lengauerTarjan.eval(bucket)
			if lengauerTarjan.sdom[minimumVertex.Index].dom.pre < index {
				bucket.dom.idom = minimumVertex
			} else {
				bucket.dom.idom = vertex
			}
		}

		// Step 2. Compute the semidominators of all nodes.
		lengauerTarjan.sdom[vertex.Index] = lengauerTarjan.parent[vertex.Index]
		for _, predecessor := range vertex.Predecessors {
			minimumVertex := lengauerTarjan.eval(predecessor)
			if lengauerTarjan.sdom[minimumVertex.Index].dom.pre < lengauerTarjan.sdom[vertex.Index].dom.pre {
				lengauerTarjan.sdom[vertex.Index] = lengauerTarjan.sdom[minimumVertex.Index]
			}
		}

		lengauerTarjan.link(lengauerTarjan.parent[vertex.Index], vertex)

		if lengauerTarjan.parent[vertex.Index] == lengauerTarjan.sdom[vertex.Index] {
			vertex.dom.idom = lengauerTarjan.parent[vertex.Index]
		} else {
			buckets[index] = buckets[lengauerTarjan.sdom[vertex.Index].dom.pre]
			buckets[lengauerTarjan.sdom[vertex.Index].dom.pre] = vertex
		}
	}

	// The final 'Step 3' is now outside the loop.
	for bucket := buckets[0]; bucket != root; bucket = buckets[bucket.dom.pre] {
		bucket.dom.idom = root
	}

	// Step 4. Explicitly define the immediate dominator of each
	// node, in preorder.
	for _, block := range preorder[1:] {
		if block == root || block == recover {
			block.dom.idom = nil
		} else {
			if block.dom.idom != lengauerTarjan.sdom[block.Index] {
				block.dom.idom = block.dom.idom.dom.idom
			}
			// Calculate Children relation as inverse of ImmediateDominator.
			block.dom.idom.dom.children = append(block.dom.idom.dom.children, block)
		}
	}

	pre, post := numberDominatorTree(root, 0, 0)
	if recover != nil {
		numberDominatorTree(recover, pre, post)
	}
}

// numberDomTree sets the pre- and post-order numbers of a depth-first
// traversal of the dominator tree rooted at `block`.  These are used to
// answer dominance queries in constant time.
func numberDominatorTree(block *BasicBlock, pre, post int32) (int32, int32) {
	block.dom.pre = pre
	nextPre := pre + 1
	nextPost := post
	for _, child := range block.dom.children {
		nextPre, nextPost = numberDominatorTree(child, nextPre, nextPost)
	}
	block.dom.post = nextPost
	nextPost++
	return nextPre, nextPost
}
