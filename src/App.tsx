import HomePage from "@/pages/home.tsx";
import {createBrowserRouter, RouterProvider} from "react-router";
import RootLayout from "@/layouts/root.tsx";
import AuthLayout from "@/layouts/auth.tsx";
import AddonDetailPage from "@/pages/addon-detail.tsx";
import { AddonDetailsTab } from "@/pages/addon-detail/details-tab.tsx";
import { AddonReadmeTab } from "@/pages/addon-detail/readme-tab.tsx";
import { AddonVersionsTab } from "@/pages/addon-detail/versions-tab.tsx";
import AddonEditPage from "@/pages/addon-edit.tsx";
import AddonNewPage from "@/pages/addon-new.tsx";
import RepoDetailPage from "@/pages/repo-detail.tsx";
import LoginPage from "@/pages/login.tsx";
import ProfilePage from "@/pages/profile.tsx";
import DevicePage from "@/pages/device.tsx";
import { ProfileAccountsTab } from "@/pages/profile/accounts-tab.tsx";
import { ProfileIntegrationsTab } from "@/pages/profile/integrations-tab.tsx";
import { ProfileReposTab } from "@/pages/profile/repos-tab.tsx";
import { ProfileTokensTab } from "@/pages/profile/tokens-tab.tsx";
import AdminServiceAccountsPage from "@/pages/admin/service-accounts.tsx";
import AdminServiceAccountDetailPage from "@/pages/admin/service-account-detail.tsx";
import { ServiceAccountGroupsTab } from "@/pages/admin/service-account-detail/groups-tab.tsx";
import { ServiceAccountTokensTab } from "@/pages/admin/service-account-detail/tokens-tab.tsx";
import { ServiceAccountWorkloadIdentityTab } from "@/pages/admin/service-account-detail/workload-identity-tab.tsx";
import AdminUsersPage from "@/pages/admin/users.tsx";
import AdminGroupsPage from "@/pages/admin/groups.tsx";
import AdminGroupDetailPage from "@/pages/admin/group-detail.tsx";
import { GroupAddonsTab } from "@/pages/admin/group-detail/addons-tab.tsx";
import { GroupMembersTab } from "@/pages/admin/group-detail/members-tab.tsx";
import { GroupServiceAccountsTab } from "@/pages/admin/group-detail/service-accounts-tab.tsx";
import { RequireAdmin } from "@/components/require-admin";

const router = createBrowserRouter([
  {
    element: <AuthLayout/>,
    children: [
      { path: "/login", element: <LoginPage/> },
      { path: "/login/device", element: <DevicePage/> },
    ],
  },
  {
    element: <RootLayout/>,
    children: [
      {path:"/", element: <HomePage/>},
      {
        path: "/profile",
        element: <ProfilePage/>,
        children: [
          { index: true, element: <ProfileReposTab/> },
          { path: "tokens", element: <ProfileTokensTab/> },
          { path: "accounts", element: <ProfileAccountsTab/> },
          { path: "integrations", element: <ProfileIntegrationsTab/> },
        ],
      },
      { path: "/addons/new", element: <AddonNewPage/> },
      {
        path: "/addons/:id",
        element: <AddonDetailPage/>,
        children: [
          { index: true, element: <AddonReadmeTab/> },
          { path: "versions", element: <AddonVersionsTab/> },
          { path: "details", element: <AddonDetailsTab/> },
        ],
      },
      { path: "/addons/:id/edit", element: <AddonEditPage/> },
      { path: "/repos/:id", element: <RepoDetailPage/> },
      {
        element: <RequireAdmin/>,
        children: [
          { path: "/admin/users", element: <AdminUsersPage/> },
          { path: "/admin/groups", element: <AdminGroupsPage/> },
          { path: "/admin/service-accounts", element: <AdminServiceAccountsPage/> },
          {
            path: "/admin/service-accounts/:id",
            element: <AdminServiceAccountDetailPage/>,
            children: [
              { index: true, element: <ServiceAccountTokensTab/> },
              { path: "groups", element: <ServiceAccountGroupsTab/> },
              { path: "workload-identity", element: <ServiceAccountWorkloadIdentityTab/> },
            ],
          },
          {
            path: "/admin/groups/:id",
            element: <AdminGroupDetailPage/>,
            children: [
              { index: true, element: <GroupMembersTab/> },
              { path: "addons", element: <GroupAddonsTab/> },
              { path: "service-accounts", element: <GroupServiceAccountsTab/> },
            ],
          },
        ],
      },
    ]
  },
]);

function App() {
  return (
    <RouterProvider router={router}/>
  )
}

export default App
