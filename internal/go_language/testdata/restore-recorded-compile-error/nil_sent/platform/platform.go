package platform

type Events chan Handler

func Queue() Events { return nil }
