package codex

func (Adapter) Prompt(dispatcher bool) string {
	if dispatcher {
		return "Используй навык $agent-desk:dispatcher. Ожидай задачи пользователя."
	}
	return "Ожидай поручения диспетчера. Ответь только «Готов»."
}
