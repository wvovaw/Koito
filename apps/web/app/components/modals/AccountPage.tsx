import { useAppContext } from "~/shared/providers/AppProvider";

import Account from "./Account";
import LoginForm from "./LoginForm";

export default function AuthForm() {
  const { user } = useAppContext();

  return <>{user ? <Account /> : <LoginForm />}</>;
}
