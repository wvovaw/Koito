import { useState, type FormEvent } from "react";

import { AsyncButton } from "~/shared/ui/AsyncButton";
import SubHeader from "~/shared/ui/SubHeader";

import { useLogin } from "../api/mutations";
import { validateLogin } from "../model/forms";

export default function LoginForm() {
  const [error, setError] = useState("");
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [remember, setRemember] = useState(false);
  const loginMutation = useLogin();

  const loginHandler = () => {
    const validation = validateLogin(username, password);
    if (!validation.submit) {
      if (validation.error) {
        setError(validation.error);
      }
      return;
    }
    setError("");
    loginMutation.mutate(
      { username, password, remember },
      { onError: (err) => setError(err instanceof Error ? err.message : String(err)) },
    );
  };

  const submitHandler = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    loginHandler();
  };

  return (
    <>
      <SubHeader>Log In</SubHeader>
      <div className="flex flex-col items-center gap-4 w-full">
        <p>
          Logging in gives you access to <strong>admin tools</strong>, such as updating images, merging items, deleting
          items, and more.
        </p>
        <form className="flex flex-col items-center gap-4 w-3/4" onSubmit={submitHandler}>
          <input
            name="koito-username"
            type="text"
            placeholder="Username"
            aria-label="Username"
            className="w-full mx-auto text-fg bg-bg rounded p-2"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
          />
          <input
            name="koito-password"
            type="password"
            placeholder="Password"
            aria-label="Password"
            className="w-full mx-auto text-fg bg-bg rounded p-2"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
          <div className="flex gap-2 items-center">
            <input
              type="checkbox"
              name="koito-remember"
              id="koito-remember"
              checked={remember}
              onChange={(e) => setRemember(e.target.checked)}
            />
            <label htmlFor="koito-remember">Remember me</label>
          </div>
          <AsyncButton type="submit" loading={loginMutation.isPending}>
            Login
          </AsyncButton>
        </form>
        <p className="text-error">{error}</p>
      </div>
    </>
  );
}
