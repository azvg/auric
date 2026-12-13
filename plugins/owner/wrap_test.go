package owner

import waProto "go.mau.fi/whatsmeow/proto/waE2E"

func wrapViewOnce(inner *waProto.Message) *waProto.Message {
	return &waProto.Message{
		ViewOnceMessage: &waProto.FutureProofMessage{Message: inner},
	}
}

func wrapViewOnceV2(inner *waProto.Message) *waProto.Message {
	return &waProto.Message{
		ViewOnceMessageV2: &waProto.FutureProofMessage{Message: inner},
	}
}

func wrapEphemeral(inner *waProto.Message) *waProto.Message {
	return &waProto.Message{
		EphemeralMessage: &waProto.FutureProofMessage{Message: inner},
	}
}

func wrapViewOnceV2Extension(inner *waProto.Message) *waProto.Message {
	return &waProto.Message{
		ViewOnceMessageV2Extension: &waProto.FutureProofMessage{Message: inner},
	}
}

func wrapDocumentWithCaption(inner *waProto.Message) *waProto.Message {
	return &waProto.Message{
		DocumentWithCaptionMessage: &waProto.FutureProofMessage{Message: inner},
	}
}
